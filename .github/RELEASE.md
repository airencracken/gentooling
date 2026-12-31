# Publish the field guide

- Update the version, examples, and download links in `site/index.html`.
  Verify the installation command and all three package identity examples against the published module. Check the API links on pkg.go.dev.
- Test the interactive example with the keyboard and check the layout on mobile and desktop.
- After the release, run the Pages workflow from `master`.

```sh
gh workflow run pages.yml --ref master -R airencracken/gentooling
```

Open the [published guide](https://airencracken.github.io/gentooling/)
and verify its assets, release links, and links to the other three projects.
