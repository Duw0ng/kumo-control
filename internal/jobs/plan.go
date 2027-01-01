package jobs

import (
	"slices"
	"sort"

	"github.com/Duw0ng/kumo-control/internal/model"
)

// Reasons a container of the project is left out of a plan.
const (
	SkipState     = "state"     // the action does not apply to its state
	SkipCompleted = "completed" // a setup task that already finished
	SkipOneOff    = "one_off"   // created by `docker compose run`
)

// Plan decides which containers receive the action and in which order:
// dependencies first to start or restart, last to stop. It never starts or
// stops anything outside the list it returns.
func Plan(project, action string, containers []model.ProjectContainer, choices map[string]bool) model.ProjectPlan {
	plan := model.ProjectPlan{Project: project, Action: action, Steps: []model.ProjectStep{}, Skipped: []model.SkippedContainer{}}
	services := map[string][]model.ProjectContainer{}
	needsHealth, setupTask := map[string]bool{}, map[string]bool{}
	for _, c := range containers {
		services[c.Service] = append(services[c.Service], c)
	}
	names := []string{}
	for name, list := range services {
		names = append(names, name)
		sort.Slice(list, func(i, j int) bool { return list[i].State.Name < list[j].State.Name })
	}
	sort.Strings(names) // a stable order for services that do not depend on each other

	order, visited := []model.ProjectContainer{}, map[string]bool{}
	var visit func(string)
	visit = func(name string) {
		if visited[name] {
			return // already placed, or a cycle that Compose would have rejected
		}
		visited[name] = true
		needed := map[string]string{}
		for _, c := range services[name] {
			for service, condition := range c.DependsOn {
				needed[service] = condition
			}
		}
		for _, service := range slices.Sorted(mapKeys(needed)) {
			visit(service)
		}
		order = append(order, services[name]...)
	}
	for _, name := range names {
		visit(name)
	}
	for _, c := range containers {
		for service, condition := range c.DependsOn {
			if condition == "service_completed_successfully" {
				setupTask[service] = true
			}
		}
	}
	if action == "stop" {
		slices.Reverse(order)
	}
	selected := []model.ProjectContainer{}
	for _, c := range order {
		reason := ""
		switch {
		case c.OneOff:
			reason = SkipOneOff
		case !allowed(action, c.State):
			reason = SkipState
		case action == "start" && setupTask[c.Service] && c.State.Status == "exited" && c.State.ExitCode == 0:
			reason = SkipCompleted
		}
		if reason != "" {
			plan.Skipped = append(plan.Skipped, model.SkippedContainer{Name: c.State.Name, State: c.State.Status, Reason: reason})
			continue
		}
		selected = append(selected, c)
		for service, condition := range c.DependsOn {
			if condition == "service_healthy" {
				needsHealth[service] = true
			}
		}
	}
	for _, c := range selected {
		plan.Steps = append(plan.Steps, model.ProjectStep{
			ID: c.ID, Name: c.State.Name, Service: c.Service, State: c.State.Status, StopTimeout: c.State.StopTimeout,
			Kind: model.ContainerKind(c.State.Image), Protected: model.IsProtected(choices, c.State.Name, c.State.Image),
			WaitHealthy: action != "stop" && needsHealth[c.Service],
		})
	}
	return plan
}

func mapKeys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
