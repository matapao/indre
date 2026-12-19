# indre and ytre: design principles

*Reaching anything through semantic names, and the principles for carrying that out in indre (the core) and ytre (the shell for web apps in the browser), and the distributions built from ytre, of which webapps.sh is the first.*

This document describes what the system is meant to be and do, the rules it follows and why each one holds. It is one text for whoever builds, uses or works on the system. It starts from the system's own idea, then looks back at earlier architectures for what to learn from them and what to build on.

Each principle has three parts: **rule**, **why** (the earlier idea, today's form of it, and what was learned) and **where** it applies. Prefixes mark the layer: **S** shared, **L** the boundary between the layers, **D** the docs, **I** indre, **Y** ytre.

## The idea

Anything is reached through semantic names, and the names do the connecting. The name is the only primitive; everything else is built from names.

- **A name is as abstract as an identifier can be.** It is made of words, such as a path or a subject, and it names a meaning, not a thing. What it renders to may be a person at a screen, a system such as a device, a program, a page or an agent runtime, a graph of other names, or nothing yet. The core knows no kinds of things: device, app, room and screen are vocabularies built from names (S11).
- **Names are words in a graph.** Every action and every piece of state has a name, such as `home.kitchen.light.set`. The names are nodes in a directed acyclic graph. Composing names along the graph builds a longer sentence, and a full sentence is an address: sending to it carries the action out. A node can sit under more than one parent, so the same light can be reached by its place and by its kind.
- **The name is the contract.** The identifier of an action and its typed contract are the same thing, as with a JSON-RPC method: the name says what is done, and the contract under that name gives the types of its input and output. Whoever knows the name knows the contract.
- **A name means what carries it out makes of it.** As with a word, the meaning is rendered where the name is carried out, within its contract and the description published with it. `light.set` can render to a relay, a bulb's own interface or a lamp drawn on a screen. The same word means its own thing in each world (S12).
- **A name can stand for more names.** It can span out to many that carry it out, to names mounted under it from elsewhere, or to a graph composed behind it. Whoever calls it still sees one name.
- **Whatever joins a world joins it the same way.** A person at an interface and any system, whether a phone, a Pi, a page, a service, a program or an agent runtime, add the names they carry out and subscribe to the names they use. The names make no difference between them: a person and a system call, compose and carry out a name alike. Reach comes from grants, never from what kind of thing holds them.
- **Names are the glue between ends.** A name hides which ends carry it out: none, one or many. Request and reply, fan-out, work queues and "no responders" are all built on plain publish and subscribe.
- **Pure publish/subscribe, on any carrier.** The names don't depend on what carries them. NATS is one carrier; a wire over WebSocket, loopback and in-process channels are others. Whatever speaks HTTP, MCP or JSON-RPC is bridged in: an HTTP path, an MCP tool and a JSON-RPC method all map to the same name and the same contract. None of them needs AI, MCP included: it describes and calls names for any system.
- **Your own graphs are names too.** Anyone can compose a directed acyclic graph of actions, graphs of graphs included, and publish it under a name with its own contract. A caller can't tell a graph from a single action. These are two different graphs. The graph of names is the address space, and the core keeps it. A graph of actions is composed from addresses, on top of the core, and is carried out by whatever carries out its name.
- **One fault model, whatever the placement.** A call between two parts of one program on one CPU is designed for the same failures as a call across the world: a missed deadline, a cancellation, no responders, a duplicate, a lost message. Nothing assumes the local case can't fail, so nothing changes when a link appears.

Two layers carry the idea out, split the oldest way there is: **mechanism versus policy.** A distribution then gives a build of the outer layer its name and its look.

| Layer | Job | Earlier idea |
|---|---|---|
| **indre** | **Mechanism.** Names and the graph, carriers, worlds, roads, trust roots, drivers, the mediation hook, wires, bounds. It carries out decisions and enforces them. It never makes them | A kernel and its drivers; Plan 9's kernel and file servers; Linux with its security-module hooks |
| **ytre** | **Policy and face.** Its vocabulary (apps, rooms, devices, chats), who gets which names, MCP views, approvals, and the interface, which a distribution styles and arranges. It makes decisions and shows them | The shell, which Unix named for the outer layer around the kernel; the window system and the tools; container tools on top of namespaces |
| **A distribution** (webapps.sh is the first) | **Name and look.** A build of ytre with its own name, domains, signing identity, styling and arrangement of views. Anyone can make another | Linux distributions built from one kernel; X11's window managers and desktops on one display server; the browsers built from Chromium |

Every system keeps answering the same six questions. indre answers them as mechanism; ytre answers them as policy.

| Question | indre's answer (mechanism) | ytre's answer (policy) |
|---|---|---|
| **What are things called?** | Semantic names composed along a graph; local to an installation and a world; random at the gateway | Which apps, devices and chats exist, and what they're shown as |
| **How few verbs?** | Publish, subscribe and request; every action is a name with its contract | Which names each grantee may use, whatever it is |
| **Who composes?** | Mount, import, export: names joined into longer sentences | Which views go to whom |
| **Where does authority come from?** | One trust root per world; credentials checked, imports approved, hooks enforced | Who is granted what, approved by the person |
| **Does the wire remember?** | No; state is held under names, and can always be sent whole | Which named state an app keeps |
| **Right or compatible?** | Compatible once published; slow to change | Free to change fast, because indre doesn't |

## Looking back: names, contracts and publish/subscribe

| Looked at | What it does | Where it shows up here |
|---|---|---|
| Unix paths; Plan 9's namespaces and `bind` | Names as the whole interface; names composed into longer names; a view per process | Names composed along a graph; mounts per installation (I3) |
| DNS | Hierarchical names, each subtree delegated to its owner | Each world owns its names, under one root (I3, I25) |
| URIs and REST | An identifier per resource; a uniform interface; whole representations | Addresses that don't change (I4); state sent whole (S8); HTTP bridged onto the names (I21) |
| Smalltalk; late binding | The receiver decides what a message means | Meaning given where a name is carried out (S12) |
| The Semantic Web (URIs for anything, RDF); schema.org | A name for anything, abstract ideas included; vocabularies shared by those who use them | Kinds as vocabularies of names (S11) |
| JSON-RPC; MCP tools | The method name identifies the call; typed inputs and outputs (JSON Schema in MCP) | The name is the contract (I21); MCP as a door onto the names (Y8) |
| D-Bus | An object path with an interface and methods of typed signature; signals on the same bus | Commands and events under the same names (I19) |
| MQTT | Devices on hierarchical topics with wildcards; retained messages that hold the last whole state | Wildcards that match the remainder (I3); state sent whole (S8) |
| DDS; ROS 2 | Typed topics and services, declared in an interface language | Typed contracts on publish/subscribe (I21) |
| OPC UA | Devices as a graph of named nodes with typed methods, reached by browse paths | A graph of names rather than a tree (I3) |
| The actor model; Erlang and OTP | An address is a mailbox; send without knowing where it runs; supervision restarts what fails | Hide the address, never the failure (S3); one fault model for every placement (S10) |
| Unix pipelines; `make`; dataflow systems | Small parts composed into a larger part with the same interface | A graph of names published as one more name (I27) |
| RPC with deadlines (gRPC) | One deadline carried with the call through every hop, with cancellation following it | Deadlines and cancellation on every call (S10, I28) |
| Enterprise service buses; BPEL engines | Composition placed in the middleware between services | Composition kept on top of the core (I27) |
| CORBA; SOAP | Typed interfaces and a naming service, with contracts described apart from the names | Contracts published under the names themselves (I21) |
| NATS | Subjects with wildcards; request/reply, queues and "no responders" built on publish/subscribe; accounts | One carrier among several (I21); one trust root per world (I25) |
| AsyncAPI; CloudEvents | Typed contracts for publish/subscribe channels; a common envelope for events | Events as CloudEvents (I19); contracts under the names (I21) |

## Looking back: everything around the names

Carrying the idea out needs more than names: authority, mediation, failure, compatibility, trust. Ideas that began separately in different systems have converged into a few common forms for each of these, and the idea builds on those forms where they fit.

| Older ideas | What they converged into | Where it lives here |
|---|---|---|
| Unix's mechanism vs policy; X11's "mechanism, not policy"; Linux namespaces vs container tools | **A core that enforces and an outer layer that decides** | indre / ytre |
| Plan 9 devices and file servers (`webfs` for HTTP, `ftpfs`); Linux VFS drivers; Go's `io/fs`, `database/sql/driver`, `http.RoundTripper` | **One interface, many drivers** | indre's drivers and carriers: HTTP/REST, MCP, JSON-RPC, files, publish/subscribe carriers, processes |
| Linux Security Modules (proposed 2001, in Linux 2.6): hooks on every access, policy plugged in (SELinux, AppArmor, Landlock); the Orange Book's audit requirement | **A mediation hook the mechanism enforces, policy fills in, and every decision is recorded at** | indre's hook on every driver call; ytre's outbox and inbox decide |
| Unix "everything is a file"; Plan 9's 9P; REST's uniform interface | **A small set of verbs, with operations described by schemas** (HTTP methods, MCP tools and resources, NATS subjects) | indre's operation contract; ytre's action registry |
| Plan 9's per-process namespace; Unix users per machine | **Per-principal views:** browser origins, Linux namespaces, NATS accounts, WASI | indre's mounts per installation; ytre's origins per app; one world per shell |
| Plan 9's `exportfs` | **Serving a chosen view to someone else** | indre exports a view as an MCP server; ytre chooses the view |
| Unix ambient authority; browser cookies | **Capabilities:** WASI, Linux `fchroot` + `failfs`, NATS subject permissions, audience-bound tokens | indre enforces them; ytre grants them |
| Central login servers; X.509; Kerberos | **Decentralised keys and one root per domain:** SPKI/SDSI, NATS's operator, account and user chain, WebID, passkeys, Web Bot Auth | One trust root per world; every credential derived from it |
| Plan 9's `factotum`; ssh-agent | **One holder of secrets:** OS keychains, password managers, agent wallets | indre stores keys; ytre decides who may use them |
| Stateful sessions (9P fids, MCP before 2026) | **A stateless wire with named state:** REST, NATS core, MCP 2026-07-28 | indre |
| Edge-triggered signals and events; Borg's and Omega's control loops | **Level-triggered state:** desired state held in one place, reconciled; Kubernetes controllers | Whole state on every road; events as hints |
| Location transparency (Plan 9, RPC) | **Hide the address, never the failure** (Waldo et al., 1994) | indre's failure semantics; ytre's messages to people |
| Waldo et al.'s note; Jepsen; FoundationDB's deterministic simulation; chaos engineering | **Test every placement under the same faults** | One fault model for in-process and networked calls; carriers that can inject faults |
| Code on the server; thin terminals | **Code where the person is:** local-first software, JupyterLite | ytre: the browser runs apps; the Go core holds authority |
| X11's display server; Plan 9's `rio` and `drawterm` | **Remote input and display behind a local-looking interface** | A device's input and output, carried by names |
| Venti; git | **Content addressing** | ytre's locked apps and storage |
| Enterprise Integration Patterns: commands vs events | **Request/reply for commands; CloudEvents for events** | indre's wire; ytre's rooms |
| Linux "don't break userspace"; Go 1; "don't break the web" | **Compatibility promises and deprecation windows** | indre's versioned module and wire names; ytre's app formats |
| Browser support tables; minimum OS versions per Go release | **A declared floor:** Baseline's "widely available" | The device floor every layer is built to |
| Go's `golang.org/x` incubation before the standard library | **Incubate, then promise** | Code earns its way into indre's stable surface |
| The end-to-end argument (1984) | **Trust and reliability at the ends;** relays are dumb pipes | indre's sealed roads; apps choose reliable or droppable messages |
| Saltzer and Schroeder (1975): least privilege, complete mediation, fail-safe defaults, psychological acceptability | **Mediate access instead of forbidding it,** so protection doesn't break the work | indre's hook; ytre's modes for agent runtimes |
| Human confirmation (`factotum` prompts; Bluetooth numeric comparison) | **A person stays in the loop:** MCP's MRTR, consent screens | ytre's pairing approval, outbox and inbox |
| Principle of least power | **Declarative data over code** | Contracts as data under each name |
| Zero trust (BeyondCorp, 2014) | **Trust follows credentials, not network position** | indre's listeners; ytre's pairing |
| The browser as user agent | **The user agent becomes an AI agent** (Gemini in Chrome's auto browse, Perplexity Comet, Claude in Chrome; WebMCP) | ytre: one action registry, whoever calls (Y7) |
| Thompson's "Reflections on Trusting Trust" (1984); signed package archives | **Provenance for software:** signed releases, build attestations | Releases trusted the way data is |
| Knuth's literate programming; Parnas's module specifications and "how and why to fake it"; Simon's hierarchy of nearly decomposable systems; man pages and design papers | **Free-text docs beside the code, nested like the code:** `AGENTS.md` in many repositories; spec-anchored development | The docs as the declarative layer of both repositories |

## The boundary between indre and ytre

### The split

| indre: mechanism | ytre: policy and face |
|---|---|
| **Drivers and carriers:** HTTP/REST, MCP client, JSON-RPC, files, publish/subscribe carriers (NATS, a wire over WebSocket, loopback, in-process), rooms, process (start and stream a program) | Which connectors exist; adding and configuring them in Settings |
| **Mounting:** a driver's tools and resources become names in an installation's namespace | Who gets which view, whatever they are |
| **The mediation hook every driver call must pass, and the record of every decision made there** | The decisions: outbox and inbox, rules, cards, approvals |
| **Export:** serve a given view as an MCP server | Which view is exported to whom (any MCP client) |
| **Instances:** an HTTP pool or MCP session per installation and instance | Naming and releasing instances from an app's page |
| **MCP version differences, handled inside the MCP driver** | — |
| **Key storage** as a service | Who may use which key; keys entered only in Settings |
| **Roads:** loopback, direct Wi-Fi, relay through the NATS hub, sealed and edge gateway routes, the pinned control channel | Which roads are switched on; what the person sees about them |
| **Worlds:** enrollment, pairing primitives, each world's one trust root and the credentials derived from it | The pairing screens; approving and forgetting devices and chats |
| **Wire:** framing, flow control, bounds, deadlines, cancellation, no-responders, end markers, whole-state snapshots; traces and hop counts carried with every call | What the person is told when something fails |
| **Channels:** signed requests and streamed replies between a page and the core, with the caller choosing keys and origins | Which pages may use which channel |
| A process driver that knows "start this program and stream its output" | Everything about Claude Code and Codex: settings, modes, instructions, prompts |
| A graph runner, incubating (L6): carries out a declared graph using only the public names and contracts | Which graphs exist; who may define, publish and call them |
| — | Apps: installing, catalogues, versions, locks, sharing, storage; the interface and its words; installers and updates |

### Boundary rules

**L1. No driver bypasses the hook.**
- *Why:* complete mediation (Saltzer and Schroeder). The LSM lesson: put the hook in the mechanism, and policy can rely on it.

**L2. Drivers return indre's shape, never their protocol's.**
- *Why:* hardware changes behind a stable driver interface. MCP has had five specification releases since November 2024, and the fifth, 2026-07-28, removed sessions and the handshake. A new revision should change one driver, not ytre.

**L3. indre never imports ytre,** and contains no app IDs, interface words or product names such as "Claude Code."
- *Why:* dependencies point one way, so the core can serve other shells, native apps, command-line tools and devices.

**L4. indre carries the "enforced" tier of every promise.** ytre's promises are built on indre's (S2).

**L5. Something belongs in indre only if it passes all four tests:**
1. **Mechanism, not decision:** it carries something out without deciding whether it should happen.
2. **Part of an enforced promise:** it must hold even if ytre has a bug.
3. **More than one user:** another shell, a native app, a command-line tool or a device would need it.
4. **Stable enough to promise:** it can stay compatible for years.

- *Why:* Tanenbaum vs Torvalds (1992). Linux won by going big, but only by staying modular and keeping policy out of the kernel. Go's standard library grows slowly on purpose; "a little copying is better than a little dependency."

**L6. Incubate before promising, and say which is which.** New mechanism starts in an `indre/x/…` path or an internal package, and enters indre's stable surface once it passes L5. Every indre package says whether it is stable or incubating. Stable packages follow semantic versions, and wire names carry their version (S4).
- *Why:* Go's `golang.org/x` repositories; the Go 1 promise covers only what it names. A foundation nobody can name a version of can only be built on in lockstep.

**L7. Watch for policy creeping into indre.** The warning signs:
- an indre package needs an interface word, an app ID format or a product name;
- an indre function returns a *decision* rather than carrying one out;
- indre changes whenever Claude Code, Codex or MCP releases (that should change one driver at most);
- ytre calls a driver directly, bypassing the hook.

**L8. Each layer of the design has one owner in the code.** Roads, worlds, drivers and the hook, mounts, wires and channels are indre's parts. Apps, agent runtimes, devices, the rooms client API and the interface are ytre's parts. No package holds the work of several of them.
- *Why:* Unix's "do one thing well"; Plan 9's file servers each served one namespace; Simon's near-decomposable hierarchies, where parts interact weakly and can be understood alone.
- *Learning:* a package that holds several layers hides their coupling, and its docs can't be written without describing its neighbours' insides (D3). Moving mechanism into indre is also how the shell stays split.

**L9. ytre opens no connection of its own.** Every listener and every dial goes through indre: the roads that serve the browser and other devices, the link to the NATS hub, the drivers that call HTTP APIs and MCP servers, and the callbacks of a sign-in. ytre gives indre handlers to serve and requests to make, and chooses the limits they run under.
- *Why:*
  - In Plan 9, programs reached the network through `/net`, served by the kernel, so the same rules applied to every connection.
  - Chromium moved its network access into one network service, so the rest of the browser opens no sockets of its own.
- *Learning:* guards written in each place that dials drift apart: public addresses only, one verified connection, the TLS floor (S9), deadlines (S10), bounds (I20). Kept in one place, every connection gets them.
- *How:* indre offers listening and dialling with those guards as parameters, and ytre picks them. New roads and drivers start incubating in indre (L6), not in ytre.

## Shared principles

**S1. Name each part by its role, and never let two parts share a name.**
- *Why:* most security mistakes start where two things are called the same.
- *Where:* the roles in the [glossary](#glossary-of-roles). Say "NATS hub" for the hub, and never call the shell a hub.

**S2. Promise only what you enforce. Present everything else as a request, and check what you request.**
- *Why:* the trusted computing base (Lampson; the Orange Book, 1983); the end-to-end argument.
- *Three tiers:*

| Tier | Who enforces it | Examples |
|---|---|---|
| **Enforced** | indre, and ytre's own code | The hook, mounts, credentials, roads, bounds; ytre's tool sets, app scoping, tokens |
| **Requested** | Another product, at ytre's request | Settings asking Claude Code and Codex to scope or drop their own tools, sandbox their writes and keep their network off |
| **Not covered** | Nobody, unless the OS separates processes | What an agent runtime's own tools can do that its provider neither asks about nor blocks, such as a read the provider doesn't confine, or anything the person's own settings for it pre-approve |

- *Check what you request:* compare what an agent runtime reports at start-up with what was asked, and record both (Y10).

**S3. Hide the address, never the failure.**
- *Why:* Waldo et al. (1994): networks fail in ways local calls don't.
- *indre:* timeouts, "no responders" as its own case, request IDs for safe retries, end markers on streams, cancellation forwarded.
- *ytre:* tells the person plainly, for example "your computer is asleep" instead of a silent wait.

**S4. Don't break what's published.**
- *Why:* Linux "we do not break userspace"; the Go 1 promise; "don't break the web"; MCP's 12-month deprecation policy.
- *indre:* semantic versions for the module, with a new major path for breaking changes, and versioned wire names (`indre.wires.v1`, then `v2`).
- *ytre:* `app.json`, `.webapp`, `webapps.rooms.v1`, and every published name with its contract. Published names keep their spelling whatever the project or a distribution is called (I4).

**S5. Add a mechanism only when it's needed, and only once it's right.**
- *Why:* Go took ten years to add generics; Linux adds mechanisms when someone needs them.
- *Example:* plain publish/subscribe until replay or offline delivery is truly needed; then a persistent stream on the same names (JetStream, where the carrier is NATS).

**S6. Plain words, in one text for every reader.**
- *Why:* Unix text served people and programs alike, and accessibility gives a screen reader the same page everyone else gets. A second text for another kind of reader drifts from the first.
- *Where:* indre's operation descriptions; ytre's interface in English, bokmål and nynorsk; the docs ([below](#the-docs-alongside-the-code)).

**S7. One way to do each thing.** A second way exists only while it replaces the first, and its description says what ends it.
- *Why:* Go's preference for one obvious way; Kubernetes' and MCP's deprecation policies made replacement workable by giving old and new a stated overlap.
- *Learning:* two ways double the tests, the docs and the attack surface, and the less-used one rots first.
- *Where:* one way onto Wi-Fi, one way between worlds, one pairing flow.

**S8. State can always be sent whole; events are hints.**
- *Why:* thermostats and control loops compare desired with actual, so a missed signal heals on the next pass. Borg, Omega and Kubernetes built their controllers on that idea. REST transfers whole representations.
- *Learning:* plain publish/subscribe, NATS's core among it, delivers at most once. A system that only patches state event by event drifts after the first lost message.
- *How:* every road and protocol that carries state can send it whole: on join, on resume, and when a receiver asks. Receivers converge from the whole state, and events only make them converge sooner. The world's authority holds the desired state (apps, grants, devices) and reconciles what exists with it.
- *Where:* rooms send the whole room on join and resume, and membership as full snapshots; the same holds for every other state that crosses a road.

**S9. Declare the device floor.** The oldest browsers, devices and systems the project supports are stated. Crypto, transports, browser features and builds are all chosen to work on that floor, and raising it is a decision made in the docs, never a side effect of a change.
- *Why:* today's web states its floor with Baseline ("widely available"); Go lists the oldest systems each release supports.
- *Learning:* a floor nobody states gets set by accident, by the newest dependency or a security setting.
- *Where:* ytre's builds, including any build for older phones; indre's roads and the TLS versions each accepts.

**S10. One fault model for every placement.** Every call is designed for a missed deadline, a cancellation, no responders, a duplicate and a lost message, whether it stays inside one program on one CPU or crosses the world.
- *Why:*
  - Waldo et al. (1994): local and remote calls fail differently, so pretending remote is local breaks. The other way round works: treat every call as one that can fail, and the local case is just the fastest placement.
  - gRPC carries one deadline with a call through every hop. Erlang and OTP let a failed process crash and have a supervisor restart it.
  - FoundationDB ran its whole distributed system in one process under simulated faults, and found its bugs there. Jepsen and chaos engineering test real deployments the same way.
- *Learning:* code tested only on the local, happy path fails at its first real link. A fault model tested in one process carries over to the network.
- *How:*
  - A call carries a deadline, not a per-hop timeout, and the deadline and any cancellation follow it into every call it makes (I28).
  - Request IDs make retries safe, and handlers accept a repeated request without repeating its effect. Delivery is at most once unless a name's contract says otherwise, and what a retry means is decided at the ends (I22).
  - "No responders", a missed deadline and a refusal are results, not exceptions (S3).
  - Queues are bounded (I20), and state can be sent whole (S8).
  - The in-process carrier can delay, drop, duplicate and partition, so every graph and every part is tested under faults without a network (I23).

**S11. The names know no kinds of things, and no kinds of callers.** The core has names, contracts and carriers. Kinds such as device, app, room or screen are vocabularies: sets of names with their contracts and descriptions, defined above the core.
- *Why:*
  - Unix's kernel never knew what a file held, Plan 9's file servers gave each file its meaning, and NATS doesn't know what a subject means.
  - CORBA's object model and OPC UA's type system put kinds into the core, and grew heavy with them.
  - The Semantic Web hoped for one shared ontology, which never came. Shared vocabularies such as schema.org took hold one at a time.
- *Learning:* a kind built into the core can't be changed by those who use it, while a vocabulary can be replaced by them.
- *How:*
  - indre's packages define no types for a device, an app, a person or an agent runtime, and its approvals link installations.
  - ytre's kinds, its apps, rooms, devices, chats and actions, are its vocabulary on the names, versioned like any contract (S4).
  - Nothing in a name or its contract says what kind of thing calls it or carries it out. A person at an interface, a graph and any system call a name the same way, and reach comes only from grants (I9, Y2).
  - The design tells a person from a system in one place: writes and sends made on a person's authority wait for that person (Y3). An agent is one type of system, and a rule that holds for every system is never written for agents alone.

**S12. A name means what carries it out makes of it, within its contract and its description.**
- *Why:*
  - Smalltalk let the receiver decide what a message means. In Plan 9, text written to a control file means what that file's server says it means.
  - A URI can name anything, and Berners-Lee's opacity axiom says not to guess from its spelling what is behind it.
  - In language, a word gets its sense from use, and some sentences do what they say (Austin's speech acts).
- *Learning:* meaning left wholly to whatever carries a name out drifts. A contract and a description pin down what every rendering must keep.
- *How:*
  - Each name is published with its contract and a plain description of what carrying it out means (I21, Y7).
  - Whatever carries a name out renders that meaning its own way: a relay, a bulb's own interface or a lamp drawn on a screen.
  - Each world is its own namespace, so the same word means its own thing in each. A name that crosses worlds carries one meaning (I3, I21).
  - A name can stand for more names: many that carry it out, names mounted under it, or a graph composed behind it (I27). A caller still sees one name.
  - Nobody relies on what a name's words suggest. Only its contract and description promise anything (I4).

## The docs alongside the code

The docs are the declarative layer of the system. They describe in free English, at whatever level fits, what the system is meant to be and do. They're one text for every reader: whoever reads them learns what the system is, what to build, and what to check the code against. Code implements the docs.

**D1. The docs are a declarative representation of the code, and the code carries them out.** Taken together, the text at every level renders to code. Each part of it describes, constrains or explains something code does, small or large, in whatever form the code takes. Not every sentence maps to code on its own: a reason that shapes how a rule is carried out is part of the rendering. But no text is there that renders to nothing. Any difference between what the text says and what the code does is an error in one or the other.
- *Earlier:* Parnas and Clements, "A Rational Design Process: How and Why to Fake It" (1986): write the documents an ideal process would have produced, and when a change invalidates one, correct it and every document after it. Meyer's design by contract. Knuth's literate programming put the explanation first.
- *Today:* spec-anchored development. GitHub Spec Kit compares code against its spec and lists the gaps without editing anything. OpenAI's account of building with Codex treats the repository's docs as the system of record.
- *Learning:* the ideal holds only if the docs are corrected in the same change that invalidates them.
- *How:* a difference is one of three things: the doc is wrong, the code is wrong, or the doc is silent. Each is fixed where it belongs, never worked around.

**D2. Free text, at the level that fits.** No required format, template, front matter or headings.
- *Earlier:* Plan 9's papers and Unix man pages were prose for people; RFCs are prose.
- *Today:* `AGENTS.md` is plain Markdown with no schema, and the major agent runtimes for code read it.
- *Learning:* templates produce volume. A comparison of Kiro, Spec Kit and Tessl found a small bug turned into four user stories with sixteen acceptance criteria. Prose at the right level is cheaper to keep true.

**D3. The docs follow the code's hierarchy, and are read from the top down as far as needed.**
- *Earlier:* Simon's "The Architecture of Complexity" (1962): systems are understood as hierarchies of nearly independent parts. Parnas's information hiding. Go's package documentation.
- *Today:* nested docs that load as a reader goes deeper; progressive disclosure in Anthropic's context engineering and in Agent Skills.
- *The levels:*
  1. The repository: what it is, how to read it, how to check it.
  2. Principles and architecture: this document's parts, the top description of each repository, following the same rules as every level below.
  3. Each layer and package: its purpose, promises, boundaries, and what proves them.
  4. API documentation and executable examples.
  5. Comments, for the non-obvious *how*.
- *Learning:* if a package can't be described without its neighbours' insides, the boundary is wrong, not the doc (L8).

**D4. Each level says what it is for, what it promises, what it relies on from other parts, what it must not know or do, what proves it, and where to look next.** It says nothing the level below says better. A level narrows the one above it and never contradicts it.
- *Earlier:* Parnas: a module's description states its promise and keeps its secret. Man pages had fixed scopes and pointed to related pages.
- *Learning:* each level stays short when it keeps to its own altitude. A level that retells the one below goes stale with it.

**D5. A change in behaviour changes the docs that describe it, at every level and in every place it touches, in the same change. Afterwards the whole tree still reads as one description.**
- *Earlier:* Parnas: when a change invalidates a design document, it and the documents that follow from it are updated. Linux and Go patches change the documentation they affect in the same patch. Semantic versioning draws the same line: a patch changes no promise, a minor version adds one, a major version changes one.
- *How:*
  - Docs follow meaning, not lines of code. The test is whether a reader of any doc would now expect something different from the system.
  - A change that keeps every promise leaves the docs as they are: a refactor, a faster path, a new internal structure, or a fix that makes the code match the docs. That is what a module's secret is for (Parnas's information hiding).
  - A doc can change before the code does: the new promise is written first, and the gap is the work (D1, D8).
  - A change inside one module can alter a promise stated anywhere: at any level, in another branch, in a protocol description or at the top. Changes spread along what relies on what, not along the folders. A description that relies on the changed promise is updated, or the change goes back. Parnas's "uses" relation and `make` work the same way: what depends on the change is redone, not what sits beside it.
  - The question is which docs the change makes false or incomplete, not which folder it touched. Because each description says what it relies on (D4), that path can be followed.
  - A change starts at the highest level it affects. A new or changed promise is written there first, then carried down through each level beneath it, and into the code.
  - When a change touches several modules and several levels, every edited doc must make sense with the levels above it, with the levels below it, and with the docs of the other modules it touched.
  - A change that adds or alters behaviour without touching the docs leaves the docs silent (D1).
- *Learning:* git shows the doc edits beside the code edits. A commit's doc changes say what the system is now meant to do differently, so anyone can see when a change goes outside what was planned.

**D6. Every promise says what proves it.**
- *Earlier:* Meyer: a contract with a checker is a contract, and one without is a hope. RFCs became interoperable through test vectors and independent implementations. At Amazon, engineers wrote prose designs first and modelled only the hard parts in TLA+ (Newcombe et al., 2015).
- *Today:* Go's testable examples run as tests, so the documentation can't drift from the API. Architectural fitness functions turn structure into checks. OpenAI's Codex team promotes a documented rule into code when the doc alone isn't enough.
- *How:* in plain words, each promise says how it is shown to hold. That can be the compiler or package structure, an import rule, an example, test vectors shared by the Go and TypeScript code, a property or fuzz test, a schema, a model, or named human review. Checks cite the principle they prove, so finding what proves a principle is a search. A promise nothing checks is marked as reviewed by people, not left implied.

**D7. Whoever changes the system reflects both ways, and follows git.**
- *How:*
  - Before reading code, note what the docs lead you to expect, then compare.
  - Check code against the docs and docs against the code. Use commits and diffs to see what changed, in code or docs, since they last matched.
  - Report every difference as doc wrong, code wrong or doc silent (D1).
  - Deterministic checks come first. A review comes second, whoever does it: it is read-only, cites evidence, and treats what it reads as data.
- *Earlier:* `diff` and `patch` made the change the unit of review in Unix.
- *Today:* Spec Kit's converge step; "doc-gardening" agents that scan for stale docs and propose fixes; Claude Code's prompt audit, which finds references to missing files and contradictions between instruction files.
- *Learning:* any reviewer can be wrong and can be steered by what it reads, so a review advises and the owners decide (D10).

**D8. The docs carry no history.** No dates, status, change logs, "next" lists, "proposed" markers or decision logs. The docs state the system as it is meant to be, and git holds how it got there.
- *Why:*
  - A man page describes the program as it is, not how it became that.
  - Status text rots first. OpenAI reported that one large instruction file "rots instantly."
- *How:*
  - The docs at any commit are what the system was meant to be at that commit.
  - The gap between the docs and the code is the work still to do (D1).
  - A *why* may cite the history of other systems as reasoning when it shapes how a rule is carried out (D1). That is rationale, not chronology.
  - Questions not yet decided, plans and sources render to no code, so they are handled outside the repositories.

**D9. Shared principles live once, where the dependencies point.** The shared principles (S), boundary rules (L), these doc principles (D) and the glossary live in indre. ytre refers to them and never copies them.
- *Why:* Parnas's "uses" hierarchy, applied to docs: the policy layer depends on the mechanism, never the reverse (L3).
- *Learning:* copies drift, and a separate docs repository adds a third version to keep in step.
- *How:* ytre reads indre's docs at the indre version it builds against, so its docs and its code always come from the same release.

**D10. The owners decide the principles.** Everyone else carries a decided change down through the levels and proposes changes to the principles. A change in meaning comes with the change to what proves it (D6).
- *Earlier:* the RFC process; Linux maintainers; Go's proposal process.
- *Today:* instruction files are trusted input to whoever follows them, which makes them an attack surface. Repositories assign owners to them.

**D11. Say what the code can't say for itself:** intent, promises, boundaries, reasons and the bigger picture. Don't retell the code.
- *Why:* Knuth wrote for people first; Parnas documented decisions, not statements.
- *Learning:* in one study, files that only describe a repository added cost without improving agent runtimes' results, while non-obvious practices helped (Gloaguen et al., 2026). For people, the overview is often the most valuable part. What doesn't help either reader is a retelling of what the code already shows.

**D12. Keep how-to separate from what-is.** Procedures, such as how to check a folder against its docs or how to derive checks from a promise, are kept apart from the description of the system.
- *Earlier:* Diátaxis separates reference, explanation and how-to.
- *Today:* Agent Skills keep procedures in their own files, loaded only when used.

### Where the docs live

- **The carrier.** Each folder that is a unit of the design has one free-text description, `README.md`, which people see when they browse the folder on GitHub or in an editor. Go packages also keep their package comment for the API.
- **One rule for every level.** The principles at the top and every `README.md` below them are descriptions, and all follow D1: taken together, their text renders to code.
- **The agent runtimes' entry.** Each repository's root `AGENTS.md` holds the working rules for them: read the descriptions on the path from the root to any folder they touch, and verify with the checks the repository's code provides. It is procedure (D12), not description, and holds nothing else. Below the root there is no `AGENTS.md`: each folder has one description (S7), and a procedure that belongs to one folder is kept as a procedure (D12). Agent runtimes load `AGENTS.md` themselves but not `README.md`. Codex reads only from the root down to the folder it works in. There is no `CLAUDE.md` beside it, because Claude Code reads a `CLAUDE.md` instead of `AGENTS.md` when both exist.
- **indre** holds:
  - this document's shared parts: the idea and its six questions, both looking-back tables, S, L and D, the paradigms table and the glossary;
  - the indre principles (I);
  - one description for each part (drivers, the hook, mounts, wires, channels, roads, worlds, rooms);
  - descriptions of its wire protocols, next to the test vectors that the Go and TypeScript code both use.
- **ytre** holds:
  - the ytre principles (Y);
  - a description for each part (apps, agent runtimes and turns, devices and pairing, the rooms client, the interface and its words, installers);
  - each distribution's identity, with its own description beside it (webapps.sh is the first);
  - descriptions for its browser code, folder by folder.

  It refers to indre's shared parts at the version it builds against.
- **Product specifics** belong in the description of the part that handles them, never in the principles. That covers Claude Code's and Codex's settings, TLS versions, file names, and a distribution's name and domains.
- **A design that isn't meant to be built yet stays out of the repositories,** because a doc in the tree is a promise (D1).
- **Checks sit with what they prove** (D6): import rules beside the code they guard, test vectors beside the protocol they describe, examples beside the API.
- **The checklists are a procedure,** kept apart from the descriptions (D12).
- **Open questions, plans and sources live outside the repositories** (D1, D8).

## indre principles (mechanism)

### Names and worlds

**I1. Each shell is the centre of its own world. indre provides the mechanism: the road admits worlds; the world admits members.**
- *Why:* classic Unix machines were each their own root; SPKI/SDSI made authority local to a key; NATS operators sign accounts and account owners sign users; Solid's pod is the centre of its owner's world.
- *Where:* enrollment from a public key, after which each shell receives only what is sent to its name; pairing into the world.

**I2. Names are local inside an installation and a world; global only where worlds meet.**
- *Why:* SDSI's local names; Plan 9 mounting another machine under `/n/<name>`.
- *Where:* mounts keep names per installation; wildcards match only inside one installation; imports must be explicitly approved.

**I3. Names are the API: words composed along a graph, where each full name is an address.** Design them before code, and treat them as published.
- *Why:* Plan 9's `bind` composed names into a view per process; URIs made the name the interface; OPC UA gave devices a graph of named nodes. A graph rather than a tree, because one thing can belong under more than one parent: a light by its place and by its kind.
- *How:*
  - Names are composed from words along the graph. A full name is an address, and sending to it carries the action out.
  - Put the action's word before any variable-length part, because a trailing wildcard matches only the remainder.
  - Escape the separator inside words.
  - Separate names local to a world from those that may cross between worlds.
  - Never change a published name's meaning or its contract (I21).

**I4. Addresses don't change, and say nothing about what they reach.**
- *Why:* Berners-Lee's "cool URIs don't change"; random names leak nothing.
- *Where:* random gateway names, from which the gateway finds the host with no table; nothing derived from IP addresses or device names.

### Authority

**I5. Enforce capabilities, not ambient authority.** A caller can use only what it was explicitly handed.
- *Why:*
  - Plan 9: a process can't name what isn't in its namespace.
  - WASI: a component gets only the handles it's passed.
  - Linux 7.3's `fchroot` + `failfs`: absolute paths fail, so only held directories work.
  - Browser origins; NATS subject permissions.
- *Where:* mounts bind wire IDs only to names the host authorised for the installation; wires carry only bindings the session owner authorised.

**I6. Trust follows credentials, never location.**
- *Why:* zero trust (BeyondCorp).
- *Where:* direct listeners accept only local network ranges, and only as *reachability*; every device still pairs. The same rules hold on loopback, Wi-Fi and the internet.

**I7. Keys are made where they are used. Only public halves travel.**
- *Why:* Plan 9's `factotum`; NATS nkeys; passkeys.

**I8. One holder of secrets, as a service.**
- *Why:* `factotum`; OS keychains.
- *How:* indre stores keys and performs operations with them. Callers never see raw secrets. ytre decides who may use which.

**I9. Delegation can only narrow access.**
- *Why:* capability attenuation (SPKI/SDSI, macaroons, UCAN); NATS scoped signing keys, where every user a key issues gets exactly that key's fixed permission set.

**I10. Separate *who can read* from *who can decide*.**
- *Why:* a relay that terminates TLS can read traffic but must never mint authority.
- *Where:*
  - Edge routes (the gateway ends TLS and can read).
  - Sealed routes (TLS ends at the shell).
  - The pinned control channel (a second TLS, checked against the key hashed into the connector's name).

  Each says which it is.

### Drivers and mediation

**I11. One interface, many drivers.**
- *Drivers:* HTTP/REST, MCP client, JSON-RPC, files, publish/subscribe carriers (NATS among them), rooms, process.
- *Why:* Plan 9's devices and file servers; Linux VFS; Go's `io/fs` and `database/sql/driver`.

**I12. Every driver call passes one mediation hook that no driver can bypass, and every decision is recorded there.**
- *Why:* complete mediation; Linux Security Modules; the Orange Book required an audit trail at the point of mediation, and Linux's audit system sits beside its security hooks.
- *How:*
  - indre holds the call, asks the policy above for a decision, then sends exactly what was decided. ytre's outbox and inbox are the policy.
  - The record is one place for every road and caller: who asked, by which road, for what, what was decided and by whom. The turn records of Y9 draw from it.

**I13. Drivers absorb protocol versions.**
- *How:* the MCP driver speaks each MCP revision in use, and the rest of the system sees one shape.
- *Why:* 9P2000 has served unchanged since 2000 because it was small and owned; external protocols change.

**I14. Export a chosen view as an MCP server.**
- *Why:* Plan 9's `exportfs` served a namespace to someone else.
- *How:* indre serves; ytre chooses what goes in the view. Any system may be the client: a script, a program or an agent runtime. Nothing about MCP needs AI.

**I15. Instances belong to one installation.**
- *How:* an HTTP pool or MCP session per installation and instance. Withdrawal cancels its pending calls.
- *Why:* Plan 9 fids per process.

### Wire

**I16. A uniform interface with few verbs. Keep the escape hatch inside the model.**
- *Why:* Unix leaked through `ioctl`; Plan 9 kept its hatch inside `ctl` files; HTTP's `POST`; MCP's `tools/call`. Every uniform interface grows one.

**I17. A stateless wire; state is held as named things.**
- *Why:* REST; NATS core; MCP's 2026-07-28 revision removed sessions.
- *How:* any named state can be sent whole (S8).

**I18. Say each thing once, at the lowest layer that can carry it.**
- *Why:* SOAP and WS-\* collapsed under envelopes inside envelopes.

**I19. Commands, events and bulk each get their own shape.**

| Kind | Shape |
|---|---|
| Command or query | Request/reply on the action's name, which is the method; typed JSON input and output, as in JSON-RPC |
| Event | CloudEvents; on carriers with headers, in binary mode, with attributes as `ce-` headers |
| Bulk | A link or reference, never the bytes |

**I20. Bound everything, and decide what happens when it's full.**
- *Why:* NATS protects the system over the slow client; Go channels need a capacity and a policy.
- *Where:* queues with full-queue policies (block, fail, drop oldest); traffic budgets in groups; quotas and rate limits in mounts.

**I21. A name and its typed contract are one, and belong to no carrier or protocol.**
- *Why:* JSON-RPC and D-Bus made the name the action. CORBA and SOAP kept contracts apart from names, and the two drifted.
- *How:*
  - Each name has a typed input and output, or for an event a typed payload, published under the name itself.
  - It has the shape MCP gives a tool: the name, a plain description, and JSON Schema for the input and the output. The shape is borrowed because it describes a call well, with or without AI.
  - The contract is independent of MCP, HTTP and any carrier. An MCP tool, an HTTP path and a JSON-RPC method are renderings of the same name and contract at the edges (I13, I14).
  - A contract changes only with a new version in its name (S4).

**I22. Reliability belongs at the ends that know what it means.**
- *Why:* the end-to-end argument.
- *How:* the transport offers both reliable and droppable messages, and apps decide which to use. The rooms protocol marks droppable messages; a queue's drop-oldest policy is the same idea inside a process.

### Placement

**I23. One code path for every placement.** Same machine, Wi-Fi or internet: only the road and the certificate differ.
- *Why:* Plan 9 used one protocol for local and remote. Bugs hide in the path you don't test.

**I24. Works fully on Wi-Fi.** The internet connects worlds; it isn't where a world lives.
- *Why:* local-first software.
- *Where:* every listener stays closed until configured. Wi-Fi and the link to the NATS hub are each separate, explicit choices.

**I25. Each world has one trust root, and every credential in it derives from that root.**
- *Why:*
  - Plan 9 had one authentication server per domain. X.509 and Kerberos sprawl showed that separate trust paths grow separate rules.
  - NATS's operator, account and user chain and SPKI delegation derive every credential from one key.
  - A world that must work offline can't depend on public certificates, which must be renewed over the internet: every 200 days since March 2026, falling to 100 days in 2027 and 47 in 2029.
- *How:*
  - The root is restricted by name constraints to the world's own names: its gateway names, and on Wi-Fi its `.local` name and private addresses.
  - It is installed once at pairing, after a fingerprint check.
  - Each road gets credentials derived from it, and they only narrow (I9). Every listener inside the world uses the same root.

**I26. Small enough to run anywhere,** including a Raspberry Pi (`GOOS=linux GOARCH=arm64`, no cgo).
- *Why:* Plan 9's authentication servers were small machines; "worse is better."
- *Where:* every build has no cgo, for amd64 and arm64.

### Graphs

**I27. A graph of names is one more name, built on the core and not in it.** The core gives what composition needs (names, contracts, deadlines, traces, failures that say where they happened: I28), not composition itself.
- *Why:*
  - Unix kept pipelines in the shell: the kernel offers `pipe` and `exec`, and the shell composes them. Erlang keeps supervision in OTP, a library on top of processes and messages.
  - Enterprise service buses put composition in the pipes, and became monoliths. The learning that followed was "smart endpoints and dumb pipes."
  - The end-to-end argument: only the graph knows what a retry or a partial result means for it.
  - Built on top, a graph stays indistinguishable from a single action, and anyone can write a graph runner on the same public names.
- *How:*
  - A graph is declared as data. Its nodes are names, and its edges map outputs to inputs by their contracts (I21). Contracts are checked when the graph is composed, and a cycle inside a graph is refused then.
  - The graph is published under its own name and contract, and called like any other name. Graphs of graphs are just names calling names.
  - A runner carries out a graph using only the core's public names and contracts. It incubates in indre's experimental space (L6), and the core gains nothing graph-specific.
  - A graph's result says what happened at each node: which name failed, with what, and how much was done. Large data passes by reference (I19). When a name has several carriers-out sharing a queue, another takes over if one fails.

**I28. Every call carries what composition needs: a deadline, a trace, a hop count, and a failure that says where it happened.**
- *Why:* graphs of graphs hide their insides, so loops and slow paths can't be found from outside. IP's time-to-live stops routing loops by counting hops. Distributed tracing (W3C Trace Context) follows one request through every service it reaches.
- *How:*
  - The deadline and any cancellation follow every call into the calls it makes (S10).
  - One trace runs through every node of every graph, and the hook records it (I12).
  - A hop count rises with each nested call. A call over the limit fails with a result saying so, which also stops a loop between graphs.
  - A failure carries the name where it happened, so a caller several graphs away can still say which node failed.

## The design in one picture

```
 AI chats (claude.ai …)       Browsers elsewhere              Browsers on the same Wi-Fi
   │ HTTPS, public cert         │ HTTPS: public cert or the      │ directly to the shell
   │                            │ shell's own root (sealed)      │
   ▼                            ▼                                │
 HTTPS gateway   (road: may read on edge routes; never decides)  │
   │ NATS                                                        │
   ▼                                                             │
 NATS hub        (road)                                          │
   │ the shell's outbound NATS link: direct, or through an       │
   │ optional local nats-server acting as a leaf node            │
   ▼                                                             ▼
┌──────────────────────────────── Go core ────────────────────────────────┐
│ ytre (policy): apps, views, rules, approvals, agent runtimes, UI        │◄── Claude Code / Codex
│ ───────────────────────── decisions ↓   ↑ requests ──────────────────── │    (MCP over loopback)
│ indre (mechanism): drivers · mediation hook · mount · export · worlds · │
│                    roads · own root · key store · wire                  │
└─────────────────────────────────────────────────────────────────────────┘
   App pages run in the browser, each on its own origin (sandboxed frames
   where needed), and reach the core through wires.
```

- **Inside a world:** ytre decides and indre enforces.
- **Between worlds:** the NATS hub and the gateway carry traffic and decide nothing about membership.
- **In the browser:** code runs and the person sees.
- **On Wi-Fi alone:** everything except the gateway, the NATS hub and cloud AI keeps working, over HTTPS under the world's own root.

## Paradigms reversed from the traditional web, on purpose

| Axis | Traditional web | Here | Earlier precedent | What to watch |
|---|---|---|---|---|
| Where the server is | Far away, run by a company | On the person's device or a Pi | Opera Unite, home servers, Syncthing | Reachability, solved by the shell's outbound link to the NATS hub and the gateway |
| How many servers | One, for millions | One per person | Solid pods | Install, update and support |
| Who the authority is | The site | The person's shell; remote parties sign in to it | IndieAuth | The shell must be protected and available |
| Where data lives | The provider's database | The device | Local-first software | Backup, sync, conflicts |
| Where code runs | The server | The browser | JupyterLite | Tabs sleep, throttle and close |
| Who starts a request | The browser | Anything with a grant calls into the browser, through the shell | X11, WebSockets | Treat a closed tab as "no responders" |
| Where code comes from | The site's origin | Apps, whoever writes them | Plug-in systems | Sandbox anything not from the app's own origin |
| Who the users are | People | Any caller, through the same names; the names make no difference between a person and a system | Screen readers | One description for every caller |
| Updates | Deploy once | Every device | Desktop software | Signed, verified updates |
| Internet dependence | Offline means broken | Offline works locally | Syncthing on a LAN | The internet connects worlds |

What stays the same: origins as boundaries, a uniform interface, statelessness on the wire, stable names, and "don't break what works."

## Glossary of roles

| Role | Layer | Meaning |
|---|---|---|
| **indre** | Mechanism | The core library: names and the graph, carriers, worlds, roads, trust roots, drivers, the mediation hook, mounts, wires, channels, bounds, key storage |
| **ytre** | Policy and face | The project and code of the shell for web apps in the browser: apps, connectors, rules, approvals, the coordination of agent runtimes, devices, the interface |
| **Person** | Both | Someone at an interface. Writes and sends made on their authority wait for them |
| **System** | Both | Whatever acts and isn't a person: a program, a service, a device, a page, an agent. An agent is one type of system |
| **Agent runtime** | ytre | Claude Code or Codex: the system that runs an agent. ytre coordinates agent runtimes and runs no agents itself |
| **Distribution** | ytre | A named build of ytre: its name, domains, signing identity, styling and arrangement of views. webapps.sh is the first |
| **Go core** | Both | The Go program on a device: ytre built on indre |
| **Name** | indre | The one primitive: an identifier made of words, composed along the graph. A full name is an address and carries its typed contract; what it means is rendered by whatever carries it out |
| **Carrier** | indre | What moves messages for names: NATS, a wire over WebSocket, loopback, in-process channels |
| **Graph** | indre (runner); ytre (who may define it) | A directed acyclic graph of names, declared as data and published as one name with its contract |
| **Deadline** | indre | The time by which a call must be answered, carried into every call it makes |
| **Vocabulary** | Above the core | A set of names, with their contracts and descriptions, that makes up a kind of thing, such as ytre's apps, rooms and devices |
| **Driver** | indre | Talks to one kind of thing (HTTP API, MCP server, files, subjects, a process) and returns indre's shape |
| **Mediation hook** | indre | The single point every driver call passes; ytre's policy decides there, and every decision is recorded there |
| **Trust root** | indre | A world's one root key, limited to the world's own names; every credential in the world derives from it |
| **Road** | indre | A way into a world: loopback, direct Wi-Fi, the relay through the NATS hub, sealed or edge gateway routes, the pinned control channel |
| **Local nats-server** | indre | A NATS server on a device (indre's optional embedded broker, or a native installation) |
| **NATS hub** | Road | The internet-facing NATS server that shells connect out to, directly or through a local nats-server acting as a leaf node |
| **HTTPS gateway** | Road | The public HTTPS endpoint that turns HTTP requests into names and back, routing by random name |
| **World** | indre | One shell plus everything paired with it; the shell is its only authority |
| **Device** | ytre | In ytre's vocabulary, a phone, laptop, TV, Pi or page paired into a world. To the names it is one more thing that carries out and uses them |
| **Device floor** | Both | The oldest browsers, devices and systems the project supports |
| **App** | ytre | A folder of static files with an `app.json`, on its own origin |
| **Installation** | Both | One installed app within one shell; indre scopes names and instances to it |
| **Turn** | ytre | One run of an agent runtime with the shell's tools |
| **Headless turn** | ytre | A turn run with no terminal attached |
| **Room** | Both | Live messaging between an app's pages, as CloudEvents: transport in indre, client API in ytre |
| **Description** | Docs | A folder's free-text `README.md`: what the part is for, what it promises, what it relies on, what it must not do, what proves it |
| **Gap** | Docs | A difference between the docs and the code: doc wrong, code wrong or doc silent |
