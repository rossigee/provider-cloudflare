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

package account

import (
	"context"
	"time"

	"github.com/cloudflare/cloudflare-go"
	"github.com/crossplane/crossplane-runtime/v2/pkg/event"
	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
	"github.com/crossplane/crossplane-runtime/v2/pkg/meta"
	"github.com/crossplane/crossplane-runtime/v2/pkg/reconciler/managed"
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv1 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/pkg/errors"
	"github.com/rossigee/provider-cloudflare/apis/account/v1beta1"
	"github.com/rossigee/provider-cloudflare/internal/clients"
	apitokenclient "github.com/rossigee/provider-cloudflare/internal/clients/account/apitoken"
	"github.com/rossigee/provider-cloudflare/internal/metrics"
	"k8s.io/client-go/util/workqueue"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
)

const (
	errNotApiToken  = "managed resource is not an ApiToken custom resource"
	errTrackPCUsage = "cannot track ProviderConfig usage"
	errGetPC        = "cannot get ProviderConfig"
	errGetCreds     = "cannot get credentials"
	errNewClient    = "cannot create new Cloudflare client"
	errObserve      = "cannot observe API token"
	errCreate       = "cannot create API token"
	errUpdate       = "cannot update API token"
	errDelete       = "cannot delete API token"
	maxConcurrency  = 5
)

// Setup adds a controller that reconciles ApiToken managed resources.
func Setup(mgr ctrl.Manager, l logging.Logger, rl workqueue.TypedRateLimiter[any]) error {
	name := managed.ControllerName(v1beta1.ApiTokenKind)

	o := controller.Options{
		RateLimiter:             nil,
		MaxConcurrentReconciles: maxConcurrency,
	}

	hc := metrics.NewInstrumentedHTTPClient(name)
	r := managed.NewReconciler(mgr,
		resource.ManagedKind(v1beta1.ApiTokenGroupVersionKind),
		managed.WithExternalConnector(&connector{
			kube: mgr.GetClient(),
			newCloudflareClientFn: func(cfg clients.Config) (*cloudflare.API, error) {
				return clients.NewClient(cfg, hc)
			},
		}),
		managed.WithLogger(l.WithValues("controller", name)),
		managed.WithRecorder(event.NewAPIRecorder(mgr.GetEventRecorder(name))),
		managed.WithPollInterval(5*time.Minute),
		managed.WithInitializers(),
		managed.WithManagementPolicies(),
	)

	return ctrl.NewControllerManagedBy(mgr).
		Named(name).
		WithOptions(o).
		For(&v1beta1.ApiToken{}).
		Complete(r)
}

type connector struct {
	kube                  client.Client
	newCloudflareClientFn func(cfg clients.Config) (*cloudflare.API, error)
}

func (c *connector) Connect(ctx context.Context, mg resource.Managed) (managed.ExternalClient, error) {
	_, ok := mg.(*v1beta1.ApiToken)
	if !ok {
		return nil, errors.New(errNotApiToken)
	}

	config, err := clients.GetConfig(ctx, c.kube, mg)
	if err != nil {
		return nil, errors.Wrap(err, errNewClient)
	}

	api, err := c.newCloudflareClientFn(*config)
	if err != nil {
		return nil, errors.Wrap(err, errNewClient)
	}

	return &external{client: apitokenclient.NewClient(api)}, nil
}

type external struct {
	client *apitokenclient.Client
}

func (e *external) Observe(ctx context.Context, mg resource.Managed) (managed.ExternalObservation, error) {
	cr, ok := mg.(*v1beta1.ApiToken)
	if !ok {
		return managed.ExternalObservation{}, errors.New(errNotApiToken)
	}

	id := meta.GetExternalName(cr)
	if id == "" {
		return managed.ExternalObservation{ResourceExists: false}, nil
	}

	obs, err := e.client.Get(ctx, id)
	if err != nil {
		return managed.ExternalObservation{}, errors.Wrap(resource.Ignore(apitokenclient.IsNotFound, err), errObserve)
	}

	cr.Status.AtProvider = *obs
	cr.SetConditions(xpv1.Available())

	return managed.ExternalObservation{
		ResourceExists:   true,
		ResourceUpToDate: apitokenclient.IsUpToDate(cr.Spec.ForProvider, *obs),
	}, nil
}

func (e *external) Create(ctx context.Context, mg resource.Managed) (managed.ExternalCreation, error) {
	cr, ok := mg.(*v1beta1.ApiToken)
	if !ok {
		return managed.ExternalCreation{}, errors.New(errNotApiToken)
	}

	cr.SetConditions(xpv1.Creating())

	obs, value, err := e.client.Create(ctx, cr.Spec.ForProvider)
	if err != nil {
		return managed.ExternalCreation{}, errors.Wrap(err, errCreate)
	}

	meta.SetExternalName(cr, obs.ID)
	cr.Status.AtProvider = *obs

	cd := managed.ConnectionDetails{}
	if value != "" {
		cd["token"] = []byte(value)
	}
	return managed.ExternalCreation{ConnectionDetails: cd}, nil
}

func (e *external) Update(ctx context.Context, mg resource.Managed) (managed.ExternalUpdate, error) {
	cr, ok := mg.(*v1beta1.ApiToken)
	if !ok {
		return managed.ExternalUpdate{}, errors.New(errNotApiToken)
	}

	id := meta.GetExternalName(cr)
	obs, err := e.client.Update(ctx, id, cr.Spec.ForProvider)
	if err != nil {
		return managed.ExternalUpdate{}, errors.Wrap(err, errUpdate)
	}
	cr.Status.AtProvider = *obs
	return managed.ExternalUpdate{}, nil
}

func (e *external) Delete(ctx context.Context, mg resource.Managed) (managed.ExternalDelete, error) {
	cr, ok := mg.(*v1beta1.ApiToken)
	if !ok {
		return managed.ExternalDelete{}, errors.New(errNotApiToken)
	}

	id := meta.GetExternalName(cr)
	if id == "" {
		return managed.ExternalDelete{}, nil
	}
	if err := e.client.Delete(ctx, id); err != nil {
		return managed.ExternalDelete{}, errors.Wrap(err, errDelete)
	}
	return managed.ExternalDelete{}, nil
}

func (e *external) Disconnect(ctx context.Context) error {
	return nil
}
