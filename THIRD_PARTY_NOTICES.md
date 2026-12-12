# Third-party notices and corresponding source

This repository includes dependencies in `vendor/`. Their original license,
copyright and notice files are retained there. The root MIT license applies to
the provider; it does not replace dependency licenses.

Release packages include the provider's `LICENSE` and `NOTICE` and a
`third-party-licenses/` directory containing vendored license/notice files.

The exact corresponding dependency source for each release is available in
`vendor/` at the matching release tag:

`https://github.com/PAKalucki/terraform-provider-azuredevops/tree/<release-tag>/vendor`

GitHub's source archives for that tag include the vendored source and notices.
This includes MPL-2.0-covered HashiCorp SDK components. Recipients may obtain,
modify and redistribute those covered files under MPL-2.0. Other dependency
licenses, including MIT, BSD and Apache-2.0, remain applicable to their respective
components. Consult each dependency's license files for its terms.

Do not remove vendored source or notices when packaging a release without
providing an equivalent source-availability and attribution mechanism.
