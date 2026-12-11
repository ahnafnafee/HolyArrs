package main

import (
	"context"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasepolicy"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins/hooks"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// wireReleasePolicy connects the Searcher to release-policy providers and
// adds the pass that ends their holds. Until the plugin engine starts, no
// provider is available.
func wireReleasePolicy(sr *sources.Searcher, reg *hooks.Registry, engine func() *plugins.Engine, optional func(jobs.Loop)) {
	sr.ReleasePolicy = func(ctx context.Context, plugin string, req releasepolicy.Request, active func() bool) (releasepolicy.Answer, error) {
		return hooks.EvaluateReleasePolicyActive(ctx, reg.Broker, plugin, req, active)
	}
	// Live is installed, approved and holding a live token now: a provider that is down gets no calls.
	sr.ReleasePolicyLive = func(id string) bool {
		pe := engine()
		return pe != nil && pe.ReleasePolicyAvailable(id) && accounts.PluginScopesCover(accounts.PluginTokenScopes(id), plugins.ReleasePolicyScope)
	}
	// Holds a provider kept end when it is removed, turned off by the owner,
	// replaced or no longer selected; one that is only down keeps them.
	optional(jobs.Loop{Name: "release_policy_holds", Label: "Release policy holds", Every: time.Minute, Run: func(ctx context.Context) error {
		pe := engine()
		if pe == nil {
			return nil
		}
		return sr.RequeueReleasePolicyHolds(ctx, pe.ReleasePolicyAvailable)
	}})
}
