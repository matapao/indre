# Working on indre

Read the descriptions first: [README.md](README.md), then the `README.md` in each folder on the path to what you
touch. The [principles](principles/README.md) hold for all of it. Note what they lead you to expect, then compare
the code with it. Report every difference as doc wrong, code wrong or doc silent.

A change in behaviour changes the descriptions it makes false, in the same commit. A change that keeps every promise
leaves them alone. The owners decide the principles: propose a change to them, don't make it.

Run the checks in [README.md](README.md#checks) and report what ran, what failed and what is untested. Tests use only
127.0.0.1, temporary data and fixtures they create. Pin workflow actions by full commit, with minimum permissions and
a time limit. Name and justify each lint suppression. Leave pushes, tags, releases and GitHub settings to the owner.

## Ask of any change

Letters and numbers are the principles.

1. **Names:** does it add or change a name? Is it composed along the graph, does it carry its contract, and is it role-specific, local and stable (S1, I3, I21)?
2. **Kinds:** does it add a kind of thing or of caller to the core where a vocabulary of names would do? Does what a name does follow from its contract and description, not from what its words suggest (S11, S12)?
3. **Authority:** was the capability handed explicitly? Can it only narrow when passed on (I5, I9)?
4. **Trust:** does anything trust a request because of where it came from (I6)?
5. **Promise:** enforced, requested or not covered? Does the description say which (S2)?
6. **Failure:** what happens if the other end is asleep, slow or gone? Is it designed and tested for the same faults in one process as across the network (S3, S10)?
7. **Bounds:** what fills up, and what happens then (I20)?
8. **Placement:** the same on loopback, Wi-Fi and through the NATS hub? With no internet (I23, I24)?
9. **Layers:** is any fact said twice in different envelopes (I18)?
10. **Compatibility:** does it change the meaning of anything published (S4)?
11. **Smallest version:** is a new mechanism really needed now (S5)?
12. **One way:** is there already a way to do this (S7)?
13. **Whole state:** can the state it carries be sent whole, and does a receiver converge from it (S8)?
14. **Floor:** does it work on the oldest supported device (S9)?
15. **Docs:** would a reader of any doc now expect something different? If so, are those docs changed at every level and place, and does the whole tree still read as one (D5)? If not, are the docs left alone? Does each new promise say what proves it (D6)? Is the text objective and to the point, with nothing that links outside the repository (D13)?

## Ask of a change to indre

16. **Does it pass all four tests of L5,** or should it incubate first (L6)?
17. **Can any path reach a driver without passing the hook** (L1)? **Is the decision recorded there** (I12)?
18. **Does it return a decision,** or carry one out (L7)?
19. **Would a release of Claude Code, Codex or MCP force a change here** beyond one driver (L2, L7)?
20. **Does it need anything from ytre** (L3)?
21. **Does every credential it uses derive from the world's one root** (I25)?
22. **Does every call carry its deadline, trace and hop count, and does a failure say where it happened** (I28)?
