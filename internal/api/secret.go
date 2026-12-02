package api

import "context"

// ListSecrets returns every secret in the project. Pages until the backend
// reports no next page. Values are never included.
func (c *Client) ListSecrets(ctx context.Context, project string) ([]Secret, error) {
	var all []Secret
	for page := 1; ; page++ {
		body := struct {
			Project  string   `json:"project"`
			Paginate paginate `json:"paginate"`
		}{project, paginate{Page: page, PerPage: 1000}}
		var out struct {
			Items    []Secret `json:"items"`
			Paginate struct {
				Next bool `json:"next"`
			} `json:"paginate"`
		}
		if err := c.Invoke(ctx, "secret.list", body, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Items...)
		if !out.Paginate.Next || len(out.Items) == 0 {
			return all, nil
		}
	}
}
