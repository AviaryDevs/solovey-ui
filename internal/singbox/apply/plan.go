package apply

import "github.com/AviaryDevs/solovey-runtime/core/entityapply"

// Plan augments committed Core effects with the Panel UI invalidation keys.
type Plan struct {
	entityapply.Plan
	objects []string
}

func NewPlan(primaryObject string) Plan {
	return Plan{objects: []string{primaryObject}}
}

func (p *Plan) IncludeObjects(objects ...string) {
	p.objects = append(p.objects, objects...)
}

func (p Plan) Objects() []string {
	return append([]string(nil), p.objects...)
}

func (p Plan) CoreEffects() entityapply.Plan { return p.Plan }
