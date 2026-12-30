package jobs

import "maps"

// ownParams are params only the Job itself needs.
var ownParams = []string{"site_link"}

// Shown is the Job as the API gives it, without the params only it needs.
func (j Job) Shown() Job {
	for _, k := range ownParams {
		if _, ok := j.Params[k]; ok {
			j.Params = maps.Clone(j.Params)
			delete(j.Params, k)
		}
	}
	return j
}
