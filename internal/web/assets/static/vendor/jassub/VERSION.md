# JASSUB (vendored)

- Version: 1.8.8 (npm `jassub`, https://registry.npmjs.org/jassub/-/jassub-1.8.8.tgz), only the
  self-contained `dist/` (`jassub.es.js`, worker, normal and SIMD wasm, `default.woff2`).
  `jassub-worker.wasm.js` is not copied (it is only for browsers without WebAssembly).
- Source code: https://github.com/ThaUnknown/jassub (tag v1.8.8).
- License: MIT (LICENSE); notices and licenses of what is compiled into the wasm (libass, FreeType, HarfBuzz,
  fontconfig, expat, brotli and FriBidi, which is LGPL-2.1+) are in COPYRIGHT. See THIRD-PARTY-LICENSES at the repository root.
- 1.8.8 is used rather than 2.x because 2.x is published as loose ES modules and requires a bundler.

| File | Bytes | sha256 |
|---|---:|---|
| jassub.es.js | 32803 | dd25d6534ccf4c7701477518064effcf81af27f1f32bc00aa18a9cf2ff102c62 |
| jassub-worker.js | 31069 | 0fb9a83f96fc39426e733a94f3e7fe4e37099324c08328450ba032b653e85707 |
| jassub-worker.wasm | 1969177 | b6e9d3b1a6318ecfb9728c03a763b1e60796ca59d454820913deec62eebb8927 |
| jassub-worker-modern.wasm | 2037220 | 465401b1b406e4f010dd2494a9cee47d78a1725b8adc3f381437fd32f0c1e9c2 |
| default.woff2 | 145972 | 886929903707c5bb28b07cd2eed69921b3d5ef5c49c73a0dd1e187ebf6546a4c |
| COPYRIGHT | 70157 | 420f27cc7703563bb12842b10244f4a4951dc8bbcc5456050e696db96533edfb |
| LICENSE | 1167 | f300758600ecf59b736407f80f6dc8338a9879a062c6bcb16cc739d14814ec75 |
