# KFP-Operator Website

this website is built using [Hugo](https://gohugo.io/) and uses the [docsy](https://www.docsy.dev/) theme

## Prerequisites

Set up the tools as described in [DEVELOPMENT.md](../DEVELOPMENT.md#set-up-the-development-environment), then install the npm dependencies:

```bash
make install-npm-dependencies
```

## Development

Run the website locally:

```bash
make serve
```

and access the website at http://localhost:1313/kfp-operator/

This writes the site into the tracked [/docs](/docs) directory. Run `make build` to restore it.

## Build

Build the website:

```bash
make build
```

This will populate the [/docs](/docs) directory, which will be served on [GitHub Pages](https://sky-uk.github.io/kfp-operator).

## Versioning
To document different versions of the KFP Operator, we store a copy of the `content/docs/` folder for each release version, under `content/versions/<version>/`.

To create a new version:
1. Run `make archive-version VERSION=<new_version>` where `new_version` is the version, e.g. `v0.6.0`
2. Ensure the new version is working correctly by validating via `make serve`
3. Generate the minified version of the website by running `make build`
4. Track the new files, commit the changes and push to the repository

## Updating the theme
1. Run `hugo mod get github.com/docsy/docsy/theme@<version>` and `hugo mod tidy`
2. Run `hugo mod npm pack` and `npm install`
3. Check the [Docsy changelog](https://www.docsy.dev/project/about/changelog/) for breaking changes and validate via `make serve`
4. Run `make build`
5. Commit `go.mod`, `go.sum`, `package.json`, `package-lock.json`, `packages/` and `docs/`

Keep `sass-embedded` at the version the Docsy release is tested with.
