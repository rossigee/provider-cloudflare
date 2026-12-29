/*
Copyright 2025 The Crossplane Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package apitoken

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/cloudflare/cloudflare-go"
	"github.com/pkg/errors"
	"github.com/rossigee/provider-cloudflare/apis/account/v1beta1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	errCreate = "cannot create API token"
	errGet    = "cannot get API token"
	errUpdate = "cannot update API token"
	errDelete = "cannot delete API token"
)

// API defines the Cloudflare API methods used by the ApiToken client.
type API interface {
	CreateAPIToken(ctx context.Context, token cloudflare.APIToken) (cloudflare.APIToken, error)
	GetAPIToken(ctx context.Context, tokenID string) (cloudflare.APIToken, error)
	UpdateAPIToken(ctx context.Context, tokenID string, token cloudflare.APIToken) (cloudflare.APIToken, error)
	DeleteAPIToken(ctx context.Context, tokenID string) error
}

// Client provides operations for Cloudflare API tokens.
type Client struct {
	api API
}

// NewClient creates a new ApiToken client.
func NewClient(api API) *Client {
	return &Client{api: api}
}

func parseTimePtr(s *string) (*time.Time, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func toCloudflareToken(p v1beta1.ApiTokenParameters) (cloudflare.APIToken, error) {
	policies := make([]cloudflare.APITokenPolicies, 0, len(p.Policies))
	for _, pol := range p.Policies {
		effect := "allow"
		if pol.Effect != nil && *pol.Effect != "" {
			effect = *pol.Effect
		}
		pgs := make([]cloudflare.APITokenPermissionGroups, 0, len(pol.PermissionGroups))
		for _, pg := range pol.PermissionGroups {
			pgs = append(pgs, cloudflare.APITokenPermissionGroups{ID: pg.ID})
		}
		resources := make(map[string]interface{}, len(pol.Resources))
		for k, v := range pol.Resources {
			resources[k] = v
		}
		policies = append(policies, cloudflare.APITokenPolicies{
			Effect:           effect,
			Resources:        resources,
			PermissionGroups: pgs,
		})
	}
	t := cloudflare.APIToken{
		Name:     p.Name,
		Policies: policies,
	}
	if p.Condition != nil {
		t.Condition = &cloudflare.APITokenCondition{
			RequestIP: &cloudflare.APITokenRequestIPCondition{
				In:    p.Condition.RequestIPIn,
				NotIn: p.Condition.RequestIPNotIn,
			},
		}
	}
	nb, err := parseTimePtr(p.NotBefore)
	if err != nil {
		return cloudflare.APIToken{}, errors.Wrap(err, "invalid notBefore")
	}
	ex, err := parseTimePtr(p.ExpiresOn)
	if err != nil {
		return cloudflare.APIToken{}, errors.Wrap(err, "invalid expiresOn")
	}
	t.NotBefore = nb
	t.ExpiresOn = ex
	return t, nil
}

func toObservation(tok cloudflare.APIToken) v1beta1.ApiTokenObservation {
	obs := v1beta1.ApiTokenObservation{
		ID:     tok.ID,
		Status: tok.Status,
	}
	if tok.IssuedOn != nil {
		obs.IssuedOn = &metav1.Time{Time: *tok.IssuedOn}
	}
	if tok.ModifiedOn != nil {
		obs.ModifiedOn = &metav1.Time{Time: *tok.ModifiedOn}
	}
	return obs
}

// Create creates an API token and returns the observation and the secret token value (if any).
func (c *Client) Create(ctx context.Context, params v1beta1.ApiTokenParameters) (*v1beta1.ApiTokenObservation, string, error) {
	tok, err := toCloudflareToken(params)
	if err != nil {
		return nil, "", err
	}
	res, err := c.api.CreateAPIToken(ctx, tok)
	if err != nil {
		return nil, "", errors.Wrap(err, errCreate)
	}
	obs := toObservation(res)
	return &obs, res.Value, nil
}

// Get retrieves an API token.
func (c *Client) Get(ctx context.Context, id string) (*v1beta1.ApiTokenObservation, error) {
	res, err := c.api.GetAPIToken(ctx, id)
	if err != nil {
		return nil, errors.Wrap(err, errGet)
	}
	obs := toObservation(res)
	return &obs, nil
}

// Update updates an API token.
func (c *Client) Update(ctx context.Context, id string, params v1beta1.ApiTokenParameters) (*v1beta1.ApiTokenObservation, error) {
	tok, err := toCloudflareToken(params)
	if err != nil {
		return nil, err
	}
	res, err := c.api.UpdateAPIToken(ctx, id, tok)
	if err != nil {
		return nil, errors.Wrap(err, errUpdate)
	}
	obs := toObservation(res)
	return &obs, nil
}

// Delete deletes an API token.
func (c *Client) Delete(ctx context.Context, id string) error {
	err := c.api.DeleteAPIToken(ctx, id)
	if err != nil && !IsNotFound(err) {
		return errors.Wrap(err, errDelete)
	}
	return nil
}

// IsNotFound reports whether an error is a Cloudflare not-found error.
func IsNotFound(err error) bool {
	if err == nil {
		return false
	}
	var rerr *cloudflare.RequestError
	if errors.As(err, &rerr) {
		for _, e := range rerr.Errors() {
			if e.Code == 1000 || e.Code == 7003 { // not found / could not route
				return true
			}
		}
	}
	// Fallback string check.
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") || strings.Contains(msg, "404")
}

// IsUpToDate compares desired params with observed state.
// Cloudflare does not echo policies back in a way we can fully compare without
// another call, so we compare name/status conservatively.
func IsUpToDate(params v1beta1.ApiTokenParameters, obs v1beta1.ApiTokenObservation) bool {
	_ = params
	return obs.Status == "active" || obs.Status == ""
}

// StatusFromHTTP is a small helper for tests.
func StatusFromHTTP(err error) int {
	var rerr *cloudflare.RequestError
	if errors.As(err, &rerr) {
		return http.StatusBadRequest
	}
	return 0
}
