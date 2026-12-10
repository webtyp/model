package model

import "webtyp.com/fmt"

// The access-control vocabulary. It lives here, next to ModuleNaming, because
// the resource that protects a record is its table (ResourceOf); a module
// protects each table it owns separately.
//
// It cannot live in the library that implements authentication (webtyp/user): that one
// imports mcp, so mcp would have to import user to type its own field, and user already
// imports mcp. A cycle. And a domain module that only wants to say "my resource is
// service_catalog" must not be forced to drag an OAuth stack behind it.
//
// model is already the zero-dependency contract every layer imports, so the vocabulary is
// free to whoever needs it. Nothing here decides WHO may do WHAT: that is policy, and
// policy belongs to the consumer, written in the consumer's own code.

// Access declares who may reach something — a route, a tool, anything an enforcer guards.
//
// It lives here, not in router or mcp, because BOTH already express these same three states
// and would otherwise each invent their own vocabulary for one idea. router encoded them
// implicitly, as combinations of (Public bool, Resource ""), which made an illegal state
// writable: a route could be marked Public AND carry a Requires, and the enforcer silently
// dropped the permission check. One declared value cannot contradict itself.
type Access uint8

const (
	// AccessGuarded (THE ZERO VALUE) requires an identity AND a permission on its Resource.
	//
	// The default is the strictest state on purpose: something that declares nothing must be
	// unreachable, not quietly open to anyone who happens to be logged in. An enforcer must
	// REJECT a guarded thing with no Resource at registration — loudly, at startup — because
	// authorizing against an empty resource denies every call while looking protected.
	AccessGuarded Access = iota

	// AccessAuthenticated requires an identity but checks no Resource. It is for operations on
	// the CALLER themselves ("who am I?"), where authentication already IS the check.
	//
	// Without this state, a `me` tool had to invent a resource ("profile") the app never
	// declared — a hole in the contract turning into policy inside a library.
	AccessAuthenticated

	// AccessPublic is reachable with no identity at all: static assets, a login page.
	// The rarest case, and the one that must be written on purpose.
	AccessPublic
)

// String renders the access level as a word.
//
// It exists because the NUMBER is actively misleading wherever a human or an agent reads
// it: the zero value is AccessGuarded, so the most protected route serializes as `0` —
// which any reader takes for "nothing declared", i.e. the opposite of the truth. A routes
// endpoint or a log line that reports the posture of a server must not invert it.
func (a Access) String() string {
	switch a {
	case AccessAuthenticated:
		return "authenticated"
	case AccessPublic:
		return "public"
	default:
		return "guarded"
	}
}

// Resource is the thing being protected: "service_catalog", "invoices".
// Build it with ResourceOf (a table) or FeatureResource (a feature); a plain string will stop compiling.
type Resource string

// Action is what may be done to a Resource. It is a CLOSED set — the four persistence
// verbs — and a SET of them: the type is a bit mask, so one Grant can carry several.
//
// Closed on purpose. Resources are open because the app's language lives there
// ("service_catalog", "invoices"); actions are not, because persistence has exactly these
// four verbs and every tool in the ecosystem already declares one of them. Leaving the verb
// open bought nothing and cost a whole class of bugs: with a free-form string, a typo
// ("raed") compiles and shows up as a denial nobody can explain.
//
// A domain verb like "approve" or "export" is NOT a fifth action: it is another resource
// ("orders:approve"), acted upon with these same four. Keep the app's vocabulary in the
// dimension that is open.
//
// The zero value is no action at all, so it grants nothing — closed by default.
type Action uint8

const (
	Create Action = 1 << iota
	Read
	Update
	Delete
)

// AllActions is every verb. This is what "full access" means for the action dimension:
// a value, not a magic "*" that each implementation parses its own way.
const AllActions = Create | Read | Update | Delete

// Has reports whether the set contains every action in want. An empty want is not a
// licence: a zero Action grants nothing.
func (a Action) Has(want Action) bool {
	if a == 0 || want == 0 {
		return false
	}
	return a&want == want
}

// The word of each action, as it appears in a rule file name, a tool name or a queued operation.
const (
	verbCreate = "create"
	verbRead   = "read"
	verbUpdate = "update"
	verbDelete = "delete"
)

// actionLetters maps each action to the character it is stored and logged as and to its word, in CRUD order.
var actionLetters = [...]struct {
	action Action
	letter byte
	verb   string
}{
	{Create, 'c', verbCreate},
	{Read, 'r', verbRead},
	{Update, 'u', verbUpdate},
	{Delete, 'd', verbDelete},
}

// Verb is the action as a word: Create -> "create". A set of actions, or none, has no word and returns "".
//
//	rule := "rule_patient_" + model.Create.Verb() + ".go" // rule_patient_create.go
func (a Action) Verb() string {
	for _, al := range actionLetters {
		if a == al.action {
			return al.verb
		}
	}
	return ""
}

// ParseVerb reads back what Verb wrote: "update" -> Update, true. Anything else (another case, a
// letter, an invented verb) is 0, false: the vocabulary is closed.
//
//	action, ok := model.ParseVerb("read") // model.Read, true
func ParseVerb(verb string) (Action, bool) {
	for _, al := range actionLetters {
		if verb == al.verb {
			return al.action, true
		}
	}
	return 0, false
}

// String renders the set as the CRUD letters: Read -> "r", Read|Update -> "ru",
// AllActions -> "crud". The empty set is "".
//
// The type is a bit mask because only a numeric type CLOSES the verb set: with a string
// type, `Requires("orders", "write")` still compiles — an invented verb nothing enforces,
// which is the bug this vocabulary exists to kill. But a raw 5 in a database column or a
// log line is unreadable, so the STORED and LOGGED form is the letters, not the bits.
//
// Representation and storage are two different questions. This is the one place they meet.
func (a Action) String() string {
	if a == 0 {
		return ""
	}
	out := make([]byte, 0, len(actionLetters))
	for _, al := range actionLetters {
		if a&al.action != 0 {
			out = append(out, al.letter)
		}
	}
	return string(out)
}

// ParseAction reads back what String wrote: "ru" -> Read|Update. Order does not matter.
//
// An unknown letter is an error, never a silent zero: a permission row that says "raed"
// must fail loudly, not quietly grant nothing (or, worse, be re-saved as no permission at
// all). An empty string parses to the empty set, which grants nothing — that is not an
// error, it is the closed default.
func ParseAction(s string) (Action, error) {
	var a Action
	for i := 0; i < len(s); i++ {
		known := false
		for _, al := range actionLetters {
			if s[i] == al.letter {
				a |= al.action
				known = true
				break
			}
		}
		if !known {
			var letters []byte
			for i, al := range actionLetters {
				if i > 0 {
					letters = append(letters, ',', ' ')
				}
				letters = append(letters, al.letter)
			}
			return 0, fmt.Err("unknown action letter:", string(s[i]), "— the verbs are", string(letters))
		}
	}
	return a, nil
}

// RoleCode is how a consumer names a role: "admin", "reception", "practitioner".
// The vocabulary belongs to the app. No library may hardcode one.
type RoleCode string

// Wildcard matches every Resource.
//
// The wildcard is MECHANISM (how a permission is matched), never POLICY: a library may
// honour it when checking, but must never grant it on its own. Handing out full access is
// a decision only the consumer can make, and it must cost an explicit, greppable line.
//
// There is no wildcard for actions: that is simply AllActions. A closed set does not need
// an escape hatch — which is exactly why it is closed.
const Wildcard Resource = "*"

// ResourceOf is the permission of an entity crud mounts: the name of its Definition. A table (a primary-key field) is
// one, and so is a read model (no key, but an Allow such as model.Read): crud requires Resource(def.Name) to read it.
// Anything else (an args DTO) gets "" — an enforcer rejects a guarded route with an empty resource at startup
// (AccessGuarded).
//
//	reg.Operation(OpListServices, h).Requires(model.ResourceOf(&ServiceModel), model.Read)
func ResourceOf(def *Definition) Resource {
	if def == nil {
		return ""
	}
	if def.Allow != 0 {
		return Resource(def.Name)
	}
	for _, f := range def.Fields {
		if f.IsPK() {
			return Resource(def.Name)
		}
	}
	return ""
}

// FeatureResource is the permission of something that is not a table — the API
// explorer, the database diagram. Declare it once, as a package variable, in the
// library that owns the feature; never inline it at a call site.
//
//	var ResourceIntrospection = model.FeatureResource("api_explorer")
func FeatureResource(name string) Resource { return Resource(name) }

// Grant is one line of a policy: what a role may do to a resource. Actions is a SET, so
// "may read and update the catalog" is one Grant, not two:
//
//	Grant{Resource: ResourceCatalog, Actions: Read | Update}
//
// The zero value grants nothing — closed by default, like everything here.
type Grant struct {
	Resource Resource
	Actions  Action
}

// Matches reports whether a Grant covers a (resource, action) pair.
//
// This is the ONE place the wildcard is interpreted, so every enforcer agrees on what it
// means. Two implementations quietly disagreeing about that is a security hole nobody would
// ever see.
func (g Grant) Matches(r Resource, a Action) bool {
	if g.Resource == "" || g.Actions == 0 {
		return false // an empty grant grants nothing
	}
	if g.Resource != Wildcard && g.Resource != r {
		return false
	}
	return g.Actions.Has(a)
}

// AnyGrant reports whether any grant covers the pair. An empty policy denies.
func AnyGrant(grants []Grant, r Resource, a Action) bool {
	for _, g := range grants {
		if g.Matches(r, a) {
			return true
		}
	}
	return false
}

// Authorizer answers whether an identity may perform an action on a resource.
//
// It is the single seam between the layer that ENFORCES access (a router, an MCP server)
// and the one that KNOWS it (an auth module). Enforcers depend on this function type,
// never on a concrete implementation.
//
// A nil Authorizer denies: the absence of an answer is not permission.
type Authorizer func(userID string, r Resource, a Action) bool

// Allowed is the safe way to consult an Authorizer: a missing one denies, instead of
// panicking or — far worse — letting the call through.
func Allowed(auth Authorizer, userID string, r Resource, a Action) bool {
	if auth == nil {
		return false
	}
	return auth(userID, r, a)
}

// RoleGrant binds a role code to one Grant. It is the shape a policy is
// DECLARED in, and the shape introspection reads it back out in.
//
// It is deliberately a pair and not a map: a role holds several grants, a
// grant is held by several roles, and a slice of pairs states that without
// picking a winner. It also keeps this package free of map iteration order,
// which the WASM targets in this ecosystem avoid.
type RoleGrant struct {
	Role  RoleCode
	Grant Grant
}

// PolicyDescriber is implemented by whoever OWNS an Authorizer when it can
// enumerate what it grants.
//
// It is optional on purpose. An Authorizer that cannot describe itself keeps
// working exactly as before; introspection then reports the permission a route
// requires without being able to say who holds it. What it must never do is
// report "nobody" when it simply did not know — see RolesFor.
type PolicyDescriber interface {
	// Grants returns every (role, grant) pair the policy declares. The order
	// is the policy's own declaration order, so a reader sees the policy as
	// its author wrote it.
	Grants() []RoleGrant
}

// RolesFor returns the role codes p grants (r, a) to, in the policy's own
// declaration order and without repeats.
//
// An EMPTY result is the finding this function exists for: a permission no
// role holds. A route requiring it is a permanent 403 that looks correctly
// declared — the exact failure that motivated this API. Callers must render
// that case loudly rather than as an empty column.
//
// A nil p returns nil. That is "unknown", not "nobody": a caller that cannot
// tell the two apart must check p != nil itself before reporting.
func RolesFor(p PolicyDescriber, r Resource, a Action) []RoleCode {
	if p == nil {
		return nil
	}
	var out []RoleCode
	for _, rg := range p.Grants() {
		if !rg.Grant.Matches(r, a) {
			continue
		}
		seen := false
		for _, have := range out {
			if have == rg.Role {
				seen = true
				break
			}
		}
		if !seen {
			out = append(out, rg.Role)
		}
	}
	return out
}
