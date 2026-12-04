package api

import "context"

func (c *Client) ListPullSecrets(ctx context.Context, project string) ([]PullSecret, error) {
	body := struct {
		Project string `json:"project"`
	}{project}
	var out struct {
		Items []PullSecret `json:"items"`
	}
	if err := c.Invoke(ctx, "pullsecret.list", body, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// GetPullSecret calls pullsecret.get. The backend also returns the password;
// PullSecretDetail has no field for it, so it is dropped on decode.
func (c *Client) GetPullSecret(ctx context.Context, project, name string) (*PullSecretDetail, error) {
	body := struct {
		Project string `json:"project"`
		Name    string `json:"name"`
	}{project, name}
	var out PullSecretDetail
	if err := c.Invoke(ctx, "pullsecret.get", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreatePullSecretParams is the pullsecret.create body without the project.
type CreatePullSecretParams struct {
	Location  string `json:"location"`
	Name      string `json:"name"`
	ServerURL string `json:"serverUrl"`
	Username  string `json:"username"`
	Password  string `json:"password"`
}

// CreatePullSecret calls pullsecret.create and returns the new id.
func (c *Client) CreatePullSecret(ctx context.Context, project string, p CreatePullSecretParams) (string, error) {
	body := struct {
		Project string `json:"project"`
		CreatePullSecretParams
	}{project, p}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.Invoke(ctx, "pullsecret.create", body, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (c *Client) DeletePullSecret(ctx context.Context, project, location, name string) error {
	body := struct {
		Project  string `json:"project"`
		Location string `json:"location"`
		Name     string `json:"name"`
	}{project, location, name}
	return c.Invoke(ctx, "pullsecret.delete", body, nil)
}
