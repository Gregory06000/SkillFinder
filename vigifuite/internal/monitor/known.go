package monitor

import (
	"fmt"
	"sort"
	"time"

	"vigifuite/internal/catalog"
	"vigifuite/internal/match"
	"vigifuite/internal/model"
)

// known réunit les fuites téléchargées et sait les rapprocher des services. Il
// n'est jamais modifié après sa création : plusieurs tâches peuvent le lire.
type known struct {
	incidents []model.Incident
	index     *match.Index
	catalog   *catalog.Catalog
	hibp      map[string]model.Incident // fuites de Have I Been Pwned, par nom
	stamp     string                    // change quand Have I Been Pwned publie du nouveau
}

func newKnown(incidents []model.Incident, c *catalog.Catalog) *known {
	k := &known{incidents: incidents, index: match.NewIndex(incidents), catalog: c, hibp: map[string]model.Incident{}}
	var last time.Time
	for _, in := range incidents {
		if in.Source == "hibp" {
			k.hibp[in.Ref] = in
			if in.Published.After(last) {
				last = in.Published
			}
		}
	}
	if len(k.hibp) > 0 {
		k.stamp = fmt.Sprintf("%d-%d", len(k.hibp), last.Unix())
	}
	return k
}

// fresh renvoie une vue qui mémorise les recherches le temps d'un calcul.
func (k *known) fresh() *view { return &view{known: k, cache: map[[2]string][]model.Incident{}} }

type view struct {
	*known
	cache map[[2]string][]model.Incident
}

func (v *view) For(s model.Service) []model.Incident {
	key := [2]string{s.Domain, s.Name}
	list, ok := v.cache[key]
	if !ok {
		list = v.index.Find(match.NewTarget(s, v.catalog.Find(s.Domain, s.Name)))
		v.cache[key] = list
	}
	return list
}

func (v *view) Breach(name string) (model.Incident, bool) {
	in, ok := v.hibp[name]
	return in, ok
}

// recent renvoie les fuites publiées depuis une date, les dernières d'abord, sans
// les articles de presse qui parlent d'autre chose.
func (k *known) recent(since time.Time, limit int) []model.Incident {
	var out []model.Incident
	for _, in := range k.incidents {
		if in.Published.After(since) && (in.Kind != model.KindPress || match.AboutLeak(in)) {
			out = append(out, in)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Published.After(out[j].Published) })
	return out[:min(limit, len(out))]
}
