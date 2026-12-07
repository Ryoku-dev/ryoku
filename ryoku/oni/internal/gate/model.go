package gate

import (
	"net/http"
	"slices"

	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/gate/route"
	"ryoku/oni/internal/llm"
)

// request is one model request after the Gate authenticated it.
type request struct {
	codec  proto.Codec
	client client
	in     incoming
	body   []byte
	// count is a request on the token counting path.
	count bool
	// header is the request's headers without any credential, which is
	// all a routed request may carry on to a provider.
	header http.Header
}

// credentialHeaders never travel past the Gate on a routed request.
var credentialHeaders = []string{"Authorization", "Proxy-Authorization", "X-Api-Key", "Cookie"}

func withoutCredentials(h http.Header) http.Header {
	out := h.Clone()
	for _, name := range credentialHeaders {
		out.Del(name)
	}
	return out
}

// serveModel answers one model request: decode it, resolve the name it
// asks for, then pass it through to the harness's own host or route it.
func (g *Gate) serveModel(w http.ResponseWriter, r *http.Request, q request) {
	acct := g.newAccount(q.client, q.codec.Kind())
	q.header = withoutCredentials(r.Header)
	in, p := q.codec.Decode(q.header, q.body)
	if p != nil {
		q.codec.WriteProblem(w, *p)
		acct.refused("", *p)
		return
	}
	acct.requested, acct.stream = in.Model, in.Stream
	// the codec cannot see the path, and only the path says a request
	// wants its tokens counted
	if q.count {
		in.CountOnly = true
	}
	if in.CountOnly {
		q.codec.WriteCount(w, in, llm.EstimateRequest(in.Request))
		return
	}
	res, p := g.resolve(q.client, in.Kind, in.Model)
	if p != nil {
		q.codec.WriteProblem(w, *p)
		acct.refused(in.Model, *p)
		return
	}
	plan := res.plan
	if res.native && q.client.passthrough && q.in.credential != "" {
		answered, p := g.passThrough(w, r, q, in, acct, res.fallback != "")
		if answered {
			return
		}
		if p != nil {
			q.codec.WriteProblem(w, *p)
			acct.refused(in.Model, *p)
			return
		}
		fallback, native, p := g.planForValue(in.Kind, in.Model, res.fallback)
		if p == nil && native {
			p = &proto.Problem{Code: proto.CodeInvalid, Message: "This client's fallback maps back to the harness's own host. Map it to a route or a model in Oni."}
		}
		if p != nil {
			q.codec.WriteProblem(w, *p)
			acct.refused(in.Model, *p)
			return
		}
		plan = fallback
		acct.note = "the harness's own host was busy, so this was routed by its fallback"
	} else if res.native {
		if _, ok := g.table().Find(nativeProvider[in.Kind]); !ok {
			// no provider of the person's own stands in for the harness's host
			p := passUnavailable(q.client, q.in, in.Kind)
			q.codec.WriteProblem(w, *p)
			acct.refused(in.Model, *p)
			return
		}
	}
	g.routed(w, r, q, in, plan, acct)
}

// serveModels lists the routes, the favourites and the models that can
// answer now, in the shape of the protocol that asked.
func (g *Gate) serveModels(w http.ResponseWriter, r *http.Request, codec proto.Codec) {
	g.mu.Lock()
	routes := g.routesLocked()
	favourites := slices.Clone(g.cfg.Favourites)
	g.mu.Unlock()
	list := make([]proto.ModelInfo, 0, len(routes))
	for _, rt := range routes {
		list = append(list, proto.ModelInfo{ID: routePrefix + rt.ID, Name: rt.Name, Owner: "oni"})
	}
	views := g.router.Models(r.Context(), false)
	seen := make(map[string]bool)
	for _, id := range favourites {
		if i := slices.IndexFunc(views, func(v route.ModelView) bool { return v.ID == id }); i >= 0 && views[i].Available {
			list = append(list, modelInfo(views[i]))
			seen[id] = true
		}
	}
	for _, v := range views {
		if v.Available && !seen[v.ID] {
			list = append(list, modelInfo(v))
			seen[v.ID] = true
		}
	}
	codec.WriteModels(w, list)
}

func modelInfo(v route.ModelView) proto.ModelInfo {
	name := v.Name
	if name == "" {
		name = v.ID
	}
	return proto.ModelInfo{ID: v.ID, Name: name, Owner: v.Provider, Context: v.Context}
}
