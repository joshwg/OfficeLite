# jupiterrider/ffi v0.8.0, patched for OfficeLite

Upstream: https://github.com/jupiterrider/ffi (MIT, see LICENSE), v0.8.0,
used by github.com/hybridgroup/yzma to call llama.cpp. go.mod at the
repository root points the module here with a replace directive.

The one change: libffi is loaded on first use instead of in `init`.

- `init.go`: the loading moved from `init` into `Ready() error`, which
  returns an error instead of panicking when libffi is missing. Every
  function that calls into libffi (PrepCif, PrepCifVar, Call, ClosureAlloc,
  ClosureFree, PrepClosureLoc, GetStructOffsets, GetVersion,
  GetVersionNumber) calls `mustReady()` first.
- `embed.go`: writing the bundled libffi (macOS, Windows) to the user cache
  folder moved from `init` into `extractEmbedded`, called by `Ready`;
  `embed_none.go` is its no-op where nothing is bundled.

Why: upstream's `init` panics on a Linux system without `libffi.so.8` and
writes a file on every start on macOS and Windows, so every OfficeLite
start paid for the grammar model whether it was used or not.
`common/proof/engine` calls `Ready` before loading llama.cpp and reports
the error as "model unavailable".

To drop the patch: when upstream loads lazily, remove the replace line
and this folder.
