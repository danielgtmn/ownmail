package updater

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Docker is the part of the Docker Engine API the updater needs.
// *engine is the real one, over the socket; tests use a fake.
type Docker interface {
	// Containers lists the containers (running or not) with label=value.
	Containers(ctx context.Context, label, value string) ([]string, error)
	Inspect(ctx context.Context, id string) (Container, error)
	Image(ctx context.Context, ref string) (ImageInfo, error)
	Pull(ctx context.Context, ref string) error
	Tag(ctx context.Context, ref, repo, tag string) error
	Stop(ctx context.Context, id string, timeout time.Duration) error
	Start(ctx context.Context, id string) error
	Rename(ctx context.Context, id, name string) error
	Remove(ctx context.Context, id string) error
	// Create makes a container from a create body (CreateBody) and returns
	// its id.
	Create(ctx context.Context, name string, body map[string]any) (string, error)
}

// Container is what the updater reads of a container. Config, HostConfig
// and the networks are kept as raw JSON so a new container gets them back
// exactly, including fields this program does not know.
type Container struct {
	ID         string
	Name       string // without the leading "/"
	ImageID    string // sha256:… of the image it runs
	Image      string // the image as configured (Config.Image)
	Labels     map[string]string
	Running    bool
	Health     string // "", "starting", "healthy", "unhealthy"
	ExitCode   int
	Config     map[string]json.RawMessage
	HostConfig map[string]json.RawMessage
	Networks   map[string]map[string]json.RawMessage
	Mounts     []Mount
}

// Mount is one entry of a container's mounts.
type Mount struct {
	Type        string `json:"Type"`
	Name        string `json:"Name"`
	Source      string `json:"Source"`
	Destination string `json:"Destination"`
	RW          bool   `json:"RW"`
}

// ImageInfo is what the updater reads of an image.
type ImageInfo struct {
	ID          string
	RepoDigests []string
	Labels      map[string]string
	// Config is the image's default container configuration (Env, Cmd,
	// Healthcheck, …), raw.
	Config map[string]json.RawMessage
}

// engine talks to the Docker Engine API over its unix socket.
type engine struct {
	http *http.Client
}

// NewEngine returns a client for the Docker Engine API at socket.
func NewEngine(socket string) Docker {
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
		MaxIdleConns:    2,
		IdleConnTimeout: 30 * time.Second,
	}
	return &engine{http: &http.Client{Transport: tr}}
}

// apiError is an answer of the Engine API that is not a success.
type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string { return fmt.Sprintf("Docker answered %d: %s", e.Status, e.Message) }

func isNotFound(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// call sends a request and decodes a JSON answer into out (if not nil).
func (e *engine) call(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = strings.NewReader(string(b))
	}
	u := "http://docker" + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.http.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach Docker: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusNotModified {
		var m struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&m)
		return &apiError{Status: resp.StatusCode, Message: m.Message}
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(out)
}

func (e *engine) Containers(ctx context.Context, label, value string) ([]string, error) {
	f, _ := json.Marshal(map[string][]string{"label": {label + "=" + value}})
	var list []struct {
		ID     string            `json:"Id"`
		Labels map[string]string `json:"Labels"`
	}
	if err := e.call(ctx, http.MethodGet, "/containers/json", url.Values{"all": {"1"}, "filters": {string(f)}}, nil, &list); err != nil {
		return nil, err
	}
	var ids []string
	for _, c := range list {
		// Checked here too, not only by Docker's filter.
		if c.Labels[label] == value {
			ids = append(ids, c.ID)
		}
	}
	return ids, nil
}

func (e *engine) Inspect(ctx context.Context, id string) (Container, error) {
	var raw struct {
		ID     string                     `json:"Id"`
		Name   string                     `json:"Name"`
		Image  string                     `json:"Image"`
		Config map[string]json.RawMessage `json:"Config"`
		State  struct {
			Running  bool `json:"Running"`
			ExitCode int  `json:"ExitCode"`
			Health   *struct {
				Status string `json:"Status"`
			} `json:"Health"`
		} `json:"State"`
		HostConfig      map[string]json.RawMessage `json:"HostConfig"`
		NetworkSettings struct {
			Networks map[string]map[string]json.RawMessage `json:"Networks"`
		} `json:"NetworkSettings"`
		Mounts []Mount `json:"Mounts"`
	}
	if err := e.call(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, nil, &raw); err != nil {
		return Container{}, err
	}
	c := Container{ID: raw.ID, Name: strings.TrimPrefix(raw.Name, "/"), ImageID: raw.Image, Running: raw.State.Running,
		ExitCode: raw.State.ExitCode, Config: raw.Config, HostConfig: raw.HostConfig, Networks: raw.NetworkSettings.Networks, Mounts: raw.Mounts}
	if raw.State.Health != nil {
		c.Health = raw.State.Health.Status
	}
	if v, ok := raw.Config["Image"]; ok {
		_ = json.Unmarshal(v, &c.Image)
	}
	if v, ok := raw.Config["Labels"]; ok {
		_ = json.Unmarshal(v, &c.Labels)
	}
	return c, nil
}

func (e *engine) Image(ctx context.Context, ref string) (ImageInfo, error) {
	var raw struct {
		ID          string                     `json:"Id"`
		RepoDigests []string                   `json:"RepoDigests"`
		Config      map[string]json.RawMessage `json:"Config"`
	}
	if err := e.call(ctx, http.MethodGet, "/images/"+ref+"/json", nil, nil, &raw); err != nil {
		return ImageInfo{}, err
	}
	info := ImageInfo{ID: raw.ID, RepoDigests: raw.RepoDigests, Config: raw.Config}
	if v, ok := raw.Config["Labels"]; ok {
		_ = json.Unmarshal(v, &info.Labels)
	}
	return info, nil
}

// Pull pulls ref (repo@sha256:…). The answer is a stream of JSON progress
// lines; an error shows up in one of them, not in the status code.
func (e *engine) Pull(ctx context.Context, ref string) error {
	u := "http://docker/images/create?" + url.Values{"fromImage": {ref}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return err
	}
	resp, err := e.http.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach Docker: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var m struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&m)
		return &apiError{Status: resp.StatusCode, Message: m.Message}
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var line struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &line) == nil && line.Error != "" {
			return fmt.Errorf("pulling %s: %s", ref, line.Error)
		}
	}
	return sc.Err()
}

func (e *engine) Tag(ctx context.Context, ref, repo, tag string) error {
	return e.call(ctx, http.MethodPost, "/images/"+ref+"/tag", url.Values{"repo": {repo}, "tag": {tag}}, nil, nil)
}

func (e *engine) Stop(ctx context.Context, id string, timeout time.Duration) error {
	q := url.Values{"t": {fmt.Sprint(int(timeout / time.Second))}}
	return e.call(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/stop", q, nil, nil)
}

func (e *engine) Start(ctx context.Context, id string) error {
	return e.call(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/start", nil, nil, nil)
}

func (e *engine) Rename(ctx context.Context, id, name string) error {
	return e.call(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/rename", url.Values{"name": {name}}, nil, nil)
}

// Remove removes a stopped container, never its volumes.
func (e *engine) Remove(ctx context.Context, id string) error {
	return e.call(ctx, http.MethodDelete, "/containers/"+url.PathEscape(id), url.Values{"v": {"0"}}, nil, nil)
}

func (e *engine) Create(ctx context.Context, name string, body map[string]any) (string, error) {
	var out struct {
		ID string `json:"Id"`
	}
	if err := e.call(ctx, http.MethodPost, "/containers/create", url.Values{"name": {name}}, body, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}
