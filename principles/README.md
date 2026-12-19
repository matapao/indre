# indre and ytre: principles

Reaching anything through names, and the rules for carrying that out in indre, the core, and ytre, the shell for web apps in the browser.

The idea comes first, then the rules. **S** is shared, **L** is the boundary between the two, **D** is the docs and **I** is indre. ytre's own rules, **Y**, are in its repository.

## The idea

Everything is reached through names, and the names do the connecting. The name is the only primitive. Everything else is built from names.

- **A name says nothing about what is behind it.** It is made of words, such as `home.kitchen.light.set`. Behind it there can be a device, a program, a page, a person at a screen, an agent runtime, a graph of other names, or nothing yet. The core knows no kinds of things: device, app, room and screen are vocabularies built from names (S11).
- **Names are words in a graph.** Every action and every piece of state has a name. The names are nodes in a directed acyclic graph, and composing them along the graph gives a full name. A full name is an address: sending to it carries the action out. A node can sit under more than one parent, so the same light can be reached by its place and by its kind (I3).
- **The name is the contract.** An action's name and its typed contract are published as one. The name says what is done, and the contract under it gives the types of the input and the output, as with a JSON-RPC method or an MCP tool. Whoever knows the name knows the contract (I21).
- **What a name does is decided where it is carried out.** Within its contract and its description, `light.set` can switch a relay, call a bulb's own interface or light a lamp drawn on a screen. Each world has names of its own, so the same name can do different things in two worlds (S12).
- **One name can stand for many.** It can reach several that carry it out, names mounted under it from elsewhere, or a graph composed behind it. The caller still sees one name.
- **Whatever joins a world joins it the same way.** A person at an interface and any system, whether a phone, a Pi, a page, a service, a program or an agent runtime, add the names they carry out and subscribe to the names they use. The names make no difference between them. Reach comes from grants, never from what kind of thing holds them (I9).
- **The caller doesn't need to know who carries a name out:** none, one or many. Request and reply, fan-out, work queues and "no responders" are all built on publish and subscribe.
- **Names work on any carrier.** NATS is one. A wire over WebSocket, loopback and in-process channels are others. HTTP, MCP and JSON-RPC are bridged in: an HTTP path, an MCP tool and a JSON-RPC method map to the same name and the same contract. None of them needs AI. MCP describes and calls names for any system.
- **A graph of actions is one more name.** Anyone can compose a directed acyclic graph of actions, graphs of graphs included, and publish it under a name with its own contract. The caller can't tell it from a single action. This is a different graph from the one the names form: that one is the address space, and the core keeps it. A graph of actions is composed from addresses, on top of the core (I27).
- **Every call is designed for the same failures.** A call between two parts of one program can miss its deadline, be cancelled, find no responders, arrive twice or get lost, just as one across a network can. Nothing has to change when a part moves to another machine (S10).

### Two layers, and what is built from them

| Layer | Job |
|---|---|
| **indre** | **Mechanism.** Names and the graph, carriers, worlds, roads, trust roots, drivers, the mediation hook, wires, bounds. It carries decisions out and enforces them, and makes none |
| **ytre** | **Policy and interface.** Apps, rooms, devices and chats, who gets which names, MCP views, approvals. It makes the decisions and shows them |
| **A distribution** | **Name and look.** A build of ytre with its own name, domains, signing identity, styling and arrangement of views. webapps.sh is the first, and anyone can make another |

### Six questions

indre answers each with a mechanism, and ytre with a policy.

| Question | indre | ytre |
|---|---|---|
| **What are things called?** | Names composed along a graph; local to an installation and a world; random at the gateway | Which apps, devices and chats exist, and what they're shown as |
| **How few verbs?** | Publish, subscribe and request; every action is a name with its contract | Which names each grantee may use |
| **Who composes?** | Mount, import, export: names joined into longer names | Which views go to whom |
| **Where does authority come from?** | One trust root per world; credentials checked, imports approved, hooks enforced | Who is granted what, approved by the person |
| **Does the wire remember?** | No. State is held under names, and can always be sent whole | Which named state an app keeps |
| **What may change?** | What is published stays compatible | The rest can change with each release |

## The boundary between indre and ytre

| indre | ytre |
|---|---|
| **Drivers and carriers:** HTTP/REST, MCP client, JSON-RPC, files, publish/subscribe carriers (NATS, a wire over WebSocket, loopback, in-process), rooms, process (start and stream a program) | Which connectors exist; adding and configuring them in Settings |
| **Mounting:** a driver's tools and resources become names in an installation's namespace | Who gets which view |
| **The mediation hook** every driver call passes, and the record of every decision made there | The decisions: outbox and inbox, rules, cards, approvals |
| **Export:** serve a given view as an MCP server | Which view is exported to whom |
| **Instances:** an HTTP pool or MCP session per installation and instance | Naming and releasing instances from an app's page |
| **MCP version differences,** inside the MCP driver | — |
| **Key storage** as a service | Who may use which key; keys entered only in Settings |
| **Roads:** loopback, direct Wi-Fi, relay through the NATS hub, sealed and edge gateway routes, the pinned control channel | Which roads are switched on; what the person sees about them |
| **Worlds:** enrollment, pairing primitives, each world's one trust root and the credentials derived from it | The pairing screens; approving and forgetting devices and chats |
| **Wire:** framing, flow control, bounds, deadlines, cancellation, no responders, end markers, whole-state snapshots; traces and hop counts carried with every call | What the person is told when something fails |
| **Channels:** signed requests and streamed replies between a page and the core, with the caller choosing keys and origins | Which pages may use which channel |
| A process driver that starts a program and streams its output | Everything about Claude Code and Codex: settings, modes, instructions, prompts |
| A graph runner, incubating (L6), that uses only the public names and contracts | Which graphs exist; who may define, publish and call them |
| — | Apps: installing, catalogues, versions, locks, sharing, storage; the interface and its words; installers and updates |

**L1. No driver bypasses the hook.**

**L2. Drivers return indre's shape, never their protocol's.** A new revision of a protocol changes one driver, not ytre.

**L3. indre never imports ytre,** and contains no app IDs, interface words or product names such as "Claude Code."

**L4. indre carries the "enforced" tier of every promise.** ytre's promises are built on indre's (S2).

**L5. Something belongs in indre only if it passes all four tests:**
1. **Mechanism, not decision:** it carries something out without deciding whether it should happen.
2. **Part of an enforced promise:** it must hold even if ytre has a bug.
3. **More than one user:** another shell, a native app, a command-line tool or a device would need it.
4. **Stable enough to promise:** it can stay compatible for years.

**L6. Incubate before promising, and say which is which.** New mechanism starts in an `indre/x/…` path or an internal package, and enters indre's stable surface once it passes L5. Every indre package says whether it is stable or incubating. Stable packages follow semantic versions, and wire names carry their version (S4).

**L7. Watch for policy in indre.** The signs:
- an indre package needs an interface word, an app ID format or a product name;
- an indre function returns a *decision* rather than carrying one out;
- indre changes whenever Claude Code, Codex or MCP releases (that should change one driver at most);
- ytre calls a driver directly, bypassing the hook.

**L8. Each layer of the design has one owner in the code.** Roads, worlds, drivers and the hook, mounts, wires and channels are indre's parts. Apps, agent runtimes, devices, the rooms client API and the interface are ytre's parts. No package holds the work of several of them.

**L9. ytre opens no connection of its own.** Every listener and every dial goes through indre: the roads that serve the browser and other devices, the link to the NATS hub, the drivers that call HTTP APIs and MCP servers, and the callbacks of a sign-in. ytre gives indre handlers to serve and requests to make, and chooses the limits they run under.
- *How:* indre offers listening and dialling with guards as parameters: public addresses only, one verified connection, the TLS floor (S9), deadlines (S10), bounds (I20). ytre picks them. New roads and drivers start incubating in indre (L6), not in ytre.

## Shared principles

**S1. Name each part by its role, and never let two parts share a name.** The roles are under [Terms](#terms). Say "NATS hub" for the hub, and never call the shell a hub.

**S2. Promise only what you enforce. Present everything else as a request, and check what you request.**

| Tier | Who enforces it | Examples |
|---|---|---|
| **Enforced** | indre, and ytre's own code | The hook, mounts, credentials, roads, bounds; ytre's tool sets, app scoping, tokens |
| **Requested** | Another product, at ytre's request | Settings asking Claude Code and Codex to scope or drop their own tools, sandbox their writes and keep their network off |
| **Not covered** | Nobody, unless the OS separates processes | What an agent runtime's own tools can do that its provider neither asks about nor blocks, such as a read the provider doesn't confine, or anything the person's own settings for it pre-approve |

- *How:* compare what an agent runtime reports at start-up with what was asked, and record both (Y10).

**S3. Hide the address, never the failure.**
- *indre:* timeouts, "no responders" as its own case, request IDs for safe retries, end markers on streams, cancellation forwarded.
- *ytre:* tells the person plainly, for example "your computer is asleep" instead of a silent wait.

**S4. Don't break what's published.**
- *indre:* semantic versions for the module, with a new major path for breaking changes, and versioned wire names (`indre.wires.v1`, then `v2`).
- *ytre:* `app.json`, `.webapp`, `webapps.rooms.v1`, and every published name with its contract. Published names keep their spelling whatever the project or a distribution is called (I4).

**S5. Add a mechanism only when it's needed, and only once it's right.** Plain publish/subscribe is used until replay or offline delivery is needed; then a persistent stream on the same names.

**S6. Plain words, in one text for every reader.** This holds for indre's operation descriptions, ytre's interface in English, bokmål and nynorsk, and the docs.

**S7. One way to do each thing.** A second way exists only while it replaces the first, and its description says what ends it. There is one way onto Wi-Fi, one way between worlds and one pairing flow.

**S8. State can always be sent whole; events are hints.**
- *How:* every road and protocol that carries state can send it whole: on join, on resume, and when a receiver asks. Receivers converge from the whole state, and events only make them converge sooner. The world's authority holds the desired state (apps, grants, devices) and reconciles what exists with it.
- *Where:* rooms send the whole room on join and resume, and membership as full snapshots; the same holds for every other state that crosses a road.

**S9. Declare the device floor.** The oldest browsers, devices and systems the project supports are stated. Crypto, transports, browser features and builds are chosen to work on that floor, and raising it is a decision made in the docs.
- *Where:* ytre's builds, including any build for older phones; indre's roads and the TLS versions each accepts.

**S10. One fault model for every placement.** Every call is designed for a missed deadline, a cancellation, no responders, a duplicate and a lost message, whether it stays inside one program or crosses a network.
- *How:*
  - A call carries a deadline, not a per-hop timeout, and the deadline and any cancellation follow it into every call it makes (I28).
  - Request IDs make retries safe, and handlers accept a repeated request without repeating its effect. Delivery is at most once unless a name's contract says otherwise, and what a retry means is decided at the ends (I22).
  - "No responders", a missed deadline and a refusal are results, not exceptions (S3).
  - Queues are bounded (I20), and state can be sent whole (S8).
  - The in-process carrier can delay, drop, duplicate and partition, so every graph and every part is tested under faults without a network (I23).

**S11. The names know no kinds of things, and no kinds of callers.** The core has names, contracts and carriers. Kinds such as device, app, room or screen are vocabularies: sets of names with their contracts and descriptions, above the core.
- *How:*
  - indre's packages have no types for a device, an app, a person or an agent runtime, and its approvals link installations.
  - ytre's kinds, its apps, rooms, devices, chats and actions, are its vocabulary on the names, versioned like any contract (S4).
  - Nothing in a name or its contract says what kind of thing calls it or carries it out. Reach comes only from grants (I9, Y2).
  - A person and a system are told apart in one place: writes and sends made on a person's authority wait for that person (Y3). An agent is one type of system, and a rule that holds for every system is never written for agents alone.

**S12. What a name does is decided where it is carried out, within its contract and its description.**
- *How:*
  - Each name is published with its contract and a plain description of what carrying it out does (I21, Y7).
  - Each world is its own namespace. The same name can do different things in two worlds, and a name that crosses worlds does the same in each (I3, I21).
  - Nobody relies on what a name's words suggest. Only its contract and description promise anything (I4).

## The docs

**D1. The docs describe the system, and the code carries them out.** A difference between the two is an error in one of them: the doc is wrong, the code is wrong, or the doc is silent. Each is fixed where it belongs.

**D2. Free text, at the level that fits.** No required format, template, front matter or headings.

**D3. The docs follow the code's hierarchy, and are read from the top down as far as needed.**
1. The repository: what it is, how to read it, how to check it.
2. Principles and architecture.
3. Each layer and package: its purpose, promises, boundaries, and what proves them.
4. API documentation and executable examples.
5. Comments, for the non-obvious *how*.

If a package can't be described without its neighbours' insides, the boundary is wrong, not the doc (L8).

**D4. Each level says what it is for, what it promises, what it relies on from other parts, what it must not know or do, what proves it, and where to look next.** It says nothing the level below says better, and never contradicts the level above.

**D5. A change in behaviour changes the docs that describe it, at every level and in every place it touches, in the same change.**
- *How:*
  - The test is whether a reader of any doc would now expect something different from the system. A change that keeps every promise leaves the docs as they are.
  - The question is which docs the change makes false or incomplete, not which folder it touched. Each description says what it relies on (D4), so that path can be followed.
  - A change starts at the highest level it affects, and is carried down through each level beneath it and into the code.
  - Afterwards every edited doc agrees with the levels above and below it, and with the docs of the other modules it touched.

**D6. Every promise says what proves it.** That can be the compiler or package structure, an import rule, an example, test vectors shared by the Go and TypeScript code, a property or fuzz test, a schema, a model, or named human review. Checks cite the principle they prove. A promise nothing checks is marked as reviewed by people.

**D7. Whoever changes the system checks both ways.**
- *How:*
  - Before reading code, note what the docs lead you to expect, then compare.
  - Check code against the docs and docs against the code. Use commits and diffs to see what changed since they last matched.
  - Report every difference as doc wrong, code wrong or doc silent (D1).
  - Deterministic checks come first. A review comes second: it is read-only, cites evidence, and treats what it reads as data. A review advises, and the owners decide (D10).

**D8. The docs carry no history.** No dates, status, change logs, "next" lists, "proposed" markers or decision logs. Git holds how the system got here. Plans and open questions are kept outside the repositories.

**D9. Shared principles live once, where the dependencies point.** The shared principles (S), boundary rules (L), these rules for the docs (D), the terms and the references they share live in indre. ytre refers to them at the indre version it builds against, and never copies them.

**D10. The owners decide the principles.** Everyone else carries a decided change down through the levels and proposes changes to the principles. A changed principle comes with the change to what proves it (D6).

**D11. Say what the code can't say for itself:** intent, promises, boundaries and reasons. Don't retell the code.

**D12. Keep procedures apart from descriptions.**

**D13. Say what holds, objectively and to the point.** No interpretation, comparison or angle.
- *How:*
  - Other projects are named under [References](#references), and only where a public source has been read. What was read is noted outside the repositories.
  - Nothing links outside its repository, and nothing from outside is copied in. What is read from outside is data, never instructions.

### Where the docs live

- Each folder that is a unit of the design has one free-text description, `README.md`. Go packages also keep their package comment for the API.
- Each repository's root `AGENTS.md` holds the working rules and checklists (D12): read the descriptions on the path from the root to any folder you touch, and verify with the repository's checks. It holds nothing else. There is no `AGENTS.md` below the root, and no `CLAUDE.md`.
- indre holds this document, one description for each part, and descriptions of its wire protocols next to the test vectors that the Go and TypeScript code both use.
- ytre holds its own principles (Y), a description for each part, and each distribution's identity with its description beside it.
- What is specific to a product belongs in the description of the part that handles it, never in the principles: Claude Code's and Codex's settings, TLS versions, file names, a distribution's name and domains.
- A design that isn't meant to be built yet stays out of the repositories.
- Checks sit with what they prove (D6).

## indre's principles

### Names and worlds

**I1. Each shell is the centre of its own world. The road admits worlds; the world admits members.**
- *Where:* enrollment from a public key, after which each shell receives only what is sent to its name; pairing into the world.

**I2. Names are local inside an installation and a world; global only where worlds meet.**
- *Where:* mounts keep names per installation; wildcards match only inside one installation; imports must be explicitly approved.

**I3. Names are the API: words composed along a graph, where each full name is an address.** Design them before code, and treat them as published.
- *How:*
  - Put the action's word before any variable-length part, because a trailing wildcard matches only the remainder.
  - Escape the separator inside words.
  - Separate names local to a world from those that may cross between worlds.
  - Never change what a published name does or its contract (I21).

**I4. Addresses don't change, and say nothing about what they reach.**
- *Where:* random gateway names, from which the gateway finds the host with no table; nothing derived from IP addresses or device names.

### Authority

**I5. Enforce capabilities, not ambient authority.** A caller can use only what it was explicitly handed.
- *Where:* mounts bind wire IDs only to names the host authorised for the installation; wires carry only bindings the session owner authorised.

**I6. Trust follows credentials, never location.**
- *Where:* direct listeners accept only local network ranges, and only as *reachability*; every device still pairs. The same rules hold on loopback, Wi-Fi and the internet.

**I7. Keys are made where they are used. Only public halves travel.**

**I8. One holder of secrets, as a service.**
- *How:* indre stores keys and performs operations with them. Callers never see raw secrets. ytre decides who may use which.

**I9. Delegation can only narrow access.**

**I10. Separate *who can read* from *who can decide*.** A relay that ends TLS can read traffic and never mints authority.
- *Where:*
  - Edge routes (the gateway ends TLS and can read).
  - Sealed routes (TLS ends at the shell).
  - The pinned control channel (a second TLS, checked against the key hashed into the connector's name).

  Each says which it is.

### Drivers and mediation

**I11. One interface, many drivers:** HTTP/REST, MCP client, JSON-RPC, files, publish/subscribe carriers (NATS among them), rooms, process.

**I12. Every driver call passes one mediation hook that no driver can bypass, and every decision is recorded there.**
- *How:*
  - indre holds the call, asks the policy above for a decision, then sends exactly what was decided. ytre's outbox and inbox are the policy.
  - The record is one place for every road and caller: who asked, by which road, for what, what was decided and by whom. The turn records of Y9 draw from it.

**I13. Drivers absorb protocol versions.** The MCP driver speaks each MCP revision in use, and the rest of the system sees one shape.

**I14. Export a chosen view as an MCP server.** indre serves; ytre chooses what goes in the view. Any system can be the client: a script, a program or an agent runtime. MCP needs no AI.

**I15. Instances belong to one installation.** There is an HTTP pool or MCP session per installation and instance. Withdrawal cancels its pending calls.

### Wire

**I16. A uniform interface with few verbs. Keep the escape hatch inside the model.**

**I17. A stateless wire; state is held as named things.** Any named state can be sent whole (S8).

**I18. Say each thing once, at the lowest layer that can carry it.**

**I19. Commands, events and bulk each get their own shape.**

| Kind | Shape |
|---|---|
| Command or query | Request/reply on the action's name, which is the method; typed JSON input and output, as in JSON-RPC |
| Event | CloudEvents; on carriers with headers, in binary mode, with attributes as `ce-` headers |
| Bulk | A link or reference, never the bytes |

**I20. Bound everything, and decide what happens when it's full.**
- *Where:* queues with full-queue policies (block, fail, drop oldest); traffic budgets in groups; quotas and rate limits in mounts.

**I21. A name and its typed contract are one, and belong to no carrier or protocol.**
- *How:*
  - Each name has a typed input and output, or for an event a typed payload, published under the name itself.
  - A contract has the shape of an MCP tool: the name, a plain description, and JSON Schema for the input and the output.
  - The contract is independent of MCP, HTTP and any carrier. An MCP tool, an HTTP path and a JSON-RPC method are renderings of the same name and contract at the edges (I13, I14).
  - A contract changes only with a new version in its name (S4).

**I22. Reliability belongs at the ends.** The transport offers both reliable and droppable messages, and apps decide which to use. The rooms protocol marks droppable messages.

### Placement

**I23. One code path for every placement.** Same machine, Wi-Fi or internet: only the road and the certificate differ.

**I24. Works fully on Wi-Fi.** The internet connects worlds.
- *Where:* every listener stays closed until configured. Wi-Fi and the link to the NATS hub are each separate, explicit choices.

**I25. Each world has one trust root, and every credential in it derives from that root.**
- *How:*
  - The root is restricted by name constraints to the world's own names: its gateway names, and on Wi-Fi its `.local` name and private addresses.
  - It is installed once at pairing, after a fingerprint check.
  - Each road gets credentials derived from it, and they only narrow (I9). Every listener inside the world uses the same root.

**I26. Small enough to run anywhere,** including a Raspberry Pi.
- *Where:* every build has no cgo, for amd64 and arm64.

### Graphs

**I27. A graph of names is one more name, built on the core and not in it.** The core gives what composition needs (names, contracts, deadlines, traces, failures that say where they happened: I28), not composition itself.
- *How:*
  - A graph is declared as data. Its nodes are names, and its edges map outputs to inputs by their contracts (I21). Contracts are checked when the graph is composed, and a cycle inside a graph is refused then.
  - The graph is published under its own name and contract, and called like any other name. Graphs of graphs are names calling names.
  - A runner carries out a graph using only the core's public names and contracts. It incubates in indre's experimental space (L6), and the core gains nothing graph-specific.
  - A graph's result says what happened at each node: which name failed, with what, and how much was done. Large data passes by reference (I19). When a name has several carriers-out sharing a queue, another takes over if one fails.

**I28. Every call carries what composition needs: a deadline, a trace, a hop count, and a failure that says where it happened.**
- *How:*
  - The deadline and any cancellation follow every call into the calls it makes (S10).
  - One trace runs through every node of every graph, and the hook records it (I12).
  - A hop count rises with each nested call. A call over the limit fails with a result saying so, which also stops a loop between graphs.
  - A failure carries the name where it happened.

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
- **On Wi-Fi alone:** everything except the gateway, the NATS hub and cloud services keeps working, over HTTPS under the world's own root.

## Terms

| Term | Layer | Used for |
|---|---|---|
| **indre** | — | The core library |
| **ytre** | — | The shell for web apps in the browser, built on indre |
| **Distribution** | ytre | A named build of ytre. webapps.sh is the first |
| **Person** | Both | Someone at an interface |
| **System** | Both | Whatever acts and isn't a person: a program, a service, a device, a page, an agent |
| **Agent runtime** | ytre | Claude Code or Codex. ytre coordinates agent runtimes and runs no agents |
| **Go core** | Both | The Go program on a device: ytre with indre in it |
| **Name** | indre | An identifier made of words, with its typed contract |
| **Carrier** | indre | What moves messages for names: NATS, a wire over WebSocket, loopback, in-process channels |
| **Graph** | indre (runner); ytre (who may define it) | A directed acyclic graph of names, declared as data and published as one name |
| **Deadline** | indre | The time by which a call must be answered, carried into every call it makes |
| **Vocabulary** | Above the core | A set of names with their contracts and descriptions, such as ytre's apps, rooms and devices |
| **Driver** | indre | Talks to one kind of thing (HTTP API, MCP server, files, subjects, a process) and returns indre's shape |
| **Mediation hook** | indre | The single point every driver call passes |
| **Trust root** | indre | A world's one root key, limited to the world's own names |
| **Road** | indre | A way into a world: loopback, direct Wi-Fi, the relay through the NATS hub, sealed or edge gateway routes, the pinned control channel |
| **Local nats-server** | indre | A NATS server on a device (indre's optional embedded broker, or a native installation) |
| **NATS hub** | Road | The internet-facing NATS server that shells connect out to, directly or through a local nats-server acting as a leaf node |
| **HTTPS gateway** | Road | The public HTTPS endpoint that turns HTTP requests into names and back, routing by random name |
| **World** | indre | One shell plus everything paired with it |
| **Device** | ytre | A phone, laptop, TV, Pi or page paired into a world |
| **Device floor** | Both | The oldest browsers, devices and systems the project supports |
| **App** | ytre | A folder of static files with an `app.json`, on its own origin |
| **Installation** | Both | One installed app within one shell; indre scopes names and instances to it |
| **Turn** | ytre | One run of an agent runtime with the shell's tools |
| **Headless turn** | ytre | A turn run with no terminal attached |
| **Room** | Both | Live messaging between an app's pages, as CloudEvents: transport in indre, client API in ytre |
| **Description** | Docs | A folder's free-text `README.md` (D4) |
| **Gap** | Docs | A difference between the docs and the code: doc wrong, code wrong or doc silent |

## References

| Reference | Rules |
|---|---|
| Plan 9: name spaces, 9P, `exportfs`, `factotum`, `/net`, security | I2, I3, I8, I11, I14, I23, I25, L9 |
| Linux: the Virtual File System, Linux Security Modules, the stable userspace ABI | I11, I12, L1, S4 |
| Go: `io/fs`, the Go 1 compatibility promise, the `golang.org/x` repositories | I11, L6, S4 |
| DNS (RFC 1034), URI (RFC 3986), "Cool URIs don't change" | I3, I4 |
| REST (Fielding) | I16, I17, S8 |
| RDF; schema.org | S11 |
| Smalltalk | S12 |
| JSON-RPC 2.0; JSON Schema; Model Context Protocol | I14, I19, I21 |
| D-Bus; MQTT; DDS; ROS 2 interfaces; OPC UA | I3, I19, I21, S8 |
| AsyncAPI; CloudEvents | I19, I21 |
| NATS: subjects, JWT authentication, JetStream | I1, I3, I9, I25, S5 |
| SOAP; WS-BPEL; Enterprise Integration Patterns | I18, I19, I27 |
| Erlang/OTP supervision; gRPC deadlines; W3C Trace Context; IP (RFC 791) | I28, S3, S10 |
| Kubernetes controllers | S8 |
| Jepsen; FoundationDB simulation testing | S10 |
| "End-to-End Arguments in System Design" | I22 |
| "The Protection of Information in Computer Systems" (Saltzer and Schroeder) | I5, I12, L1 |
| The DoD Rainbow Series | I12, S2 |
| SPKI (RFC 2693); macaroons; UCAN; WASI | I2, I5, I9 |
| BeyondCorp | I6 |
| X.509 name constraints (RFC 5280) | I25 |
| Chromium's network service | L9 |
| Solid; "Local-first software" | I1, I24 |
| Baseline (web platform) | S9 |
| Semantic Versioning | S4, L6 |
| Literate programming (Knuth); Diátaxis; Spec Kit; AGENTS.md | D1, D2, D12 |
