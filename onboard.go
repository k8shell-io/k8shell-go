// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"context"
	"net/url"
	"strconv"
)

// OnboardRuleFilter narrows the results of ListOnboardRules. Zero values
// impose no restriction on that field.
type OnboardRuleFilter struct {
	IDP    string
	Status string
	Action string
}

// ListOnboardRules returns the onboard rules scoped to org, optionally
// narrowed by filter, via the resource's _query endpoint (there is no plain
// list endpoint for onboard rules). Passing action="waitlist" via filter is
// how a caller renders the pending approval queue — there is no separate
// endpoint for that. It needs the permission onboardrule:list.
func (c *Client) ListOnboardRules(ctx context.Context, org string, filter OnboardRuleFilter) ([]OnboardRule, error) {
	conditions := []QueryCondition{}
	for _, f := range []struct{ field, value string }{
		{"idp", filter.IDP}, {"status", filter.Status}, {"action", filter.Action},
	} {
		if f.value != "" {
			conditions = append(conditions, QueryCondition{Field: f.field, Op: "eq", Value: []string{f.value}})
		}
	}
	return allPages(func(limit, offset int64) ([]OnboardRule, error) {
		query := QueryPayload{Page: &QueryPage{Limit: limit, Offset: offset}}
		if len(conditions) > 0 {
			query.Filters = &QueryFilters{Op: "and", Conditions: conditions}
		}
		var rules []OnboardRule
		if err := c.post(ctx, "/organizations/"+url.PathEscape(org)+"/onboard-rules/_query", query, &rules); err != nil {
			return nil, err
		}
		return rules, nil
	})
}

// CreateOnboardRule registers a new onboard rule scoped to org — a standing
// pattern policy, or a one-off decision for a specific username — and returns
// it. It needs the permission onboardrule:create.
func (c *Client) CreateOnboardRule(ctx context.Context, org string, req OnboardRuleCreateRequest) (*OnboardRule, error) {
	var rule OnboardRule
	if err := c.post(ctx, "/organizations/"+url.PathEscape(org)+"/onboard-rules", req, &rule); err != nil {
		return nil, err
	}
	return &rule, nil
}

// UpdateOnboardRule fully replaces the mutable fields of an onboard rule and
// returns the updated record. idp and org are immutable — delete and recreate
// the rule to change them. UsernamePattern is required. It needs the
// permission onboardrule:update.
func (c *Client) UpdateOnboardRule(ctx context.Context, org string, id int64, req OnboardRuleUpdateRequest) (*OnboardRule, error) {
	var rule OnboardRule
	if err := c.patch(ctx, "/organizations/"+url.PathEscape(org)+"/onboard-rules/"+strconv.FormatInt(id, 10), req, &rule); err != nil {
		return nil, err
	}
	return &rule, nil
}

// DeleteOnboardRule removes an onboard rule from the registry. It needs the
// permission onboardrule:delete.
func (c *Client) DeleteOnboardRule(ctx context.Context, org string, id int64) error {
	return c.delete(ctx, "/organizations/"+url.PathEscape(org)+"/onboard-rules/"+strconv.FormatInt(id, 10), nil, nil)
}

// OnboardApproval is the result of ApproveOnboardRule.
type OnboardApproval struct {
	Approved bool `json:"approved"`
	// Onboarded is false when the rule was approved but the user could not be
	// onboarded yet: that happens at the user's next login. Message says so.
	Onboarded bool         `json:"onboarded"`
	User      *UserProfile `json:"user,omitzero"`
	Message   string       `json:"message,omitzero"`
}

// ApproveOnboardRule approves a pending ("waitlist") onboard rule, flipping
// its action to "allow", and immediately onboards the user it names rather
// than waiting for their next login attempt. When that is not possible,
// Onboarded is false and it happens at the next sign-in. It needs the
// permission onboardrule:update.
func (c *Client) ApproveOnboardRule(ctx context.Context, org string, id int64) (*OnboardApproval, error) {
	var out OnboardApproval
	if err := c.post(ctx, "/organizations/"+url.PathEscape(org)+"/onboard-rules/"+strconv.FormatInt(id, 10)+"/approve", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RejectOnboardRule rejects a pending ("waitlist") onboard rule, flipping its
// action to "reject" so the user cannot re-trigger a new waitlist entry by
// trying again, and returns the updated rule. It needs the permission
// onboardrule:update.
func (c *Client) RejectOnboardRule(ctx context.Context, org string, id int64, req OnboardRuleRejectRequest) (*OnboardRule, error) {
	var rule OnboardRule
	if err := c.post(ctx, "/organizations/"+url.PathEscape(org)+"/onboard-rules/"+strconv.FormatInt(id, 10)+"/reject", req, &rule); err != nil {
		return nil, err
	}
	return &rule, nil
}
