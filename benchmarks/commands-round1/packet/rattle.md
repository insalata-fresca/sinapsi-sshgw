# Rattle

The container has the Rattle toolchain of commit `3237c1496bb7` with Bazel, without network. Your package is the folder `pkg/` here. In the container it is mounted as `//commands/...` of the Bazel workspace:

```sh
./run 'bazel --output_user_root=/work/.cache/bazel test --jobs=8 //commands/...'
```

`/out` in the container is your folder `out/`. Everything else in the container is lost when it ends, so copy the program to `/out/commands`. Offline help in the container: `/work/rattle-repo/README.md`, `/work/rattle-repo/rattle/docs`, `/work/rattle-repo/rattle/reference`, `/work/rattle-repo/rattle/examples`, `/work/rattle-repo/skills`. Read these from inside the container only.

The whole program goes through the proof checker in one build: safety is always checked, the rest is what you write into the specification. A small number of clear, strong statements about the program that runs is worth more than many weak ones. No axiom, no foreign code, no skipped proof. In this language `/work` in START.md means `/work/rattle-repo/rattle`.
