# Documentation

Built with Material for MkDocs

Config file: `mkdocs.yml`
Directory: `docs/`
Docs build pipeline: `.github/workflows/deploy-docs.yml`

The pipeline builds the site with `mkdocs build --strict` and uploads it as the `site` artifact.
On `main`, the docs hub pulls that artifact and serves it at `https://docs.ichrisbirch.com/life/`,
behind the login. On a pull request, the run builds and uploads the site for a check alone.
Nothing publishes to GitHub Pages.

The hub finds the run by the workflow's path. Renaming or moving the file stops publishing
without failing anything.

Refer to [CICD](cicd.md) for a description of the pipeline.

## Diagrams

[Online FlowChart & Diagrams Editor - Mermaid Live Editor](https://mermaid.live/edit)

[GitHub - mingrammer/diagrams: Diagram as Code for prototyping cloud system architectures](https://github.com/mingrammer/diagrams)

### TODO: Read these things

[Vale.sh - A linter for prose](https://vale.sh)

[Python's doctest: Document and Test Your Code at Once – Real Python](https://realpython.com/python-doctest/)

Awesome documentation example for small project:
[Documentation — pypdf 3.5.1 documentation](https://pypdf.readthedocs.io/en/stable/dev/documentation.html)

[A Guide to Writing Your First Software Documentation — SitePointSitePoint](https://www.sitepoint.com/writing-software-documentation/)

[How to Write Documentation For Your Next Software Development Project](https://www.freecodecamp.org/news/how-to-write-documentation-for-your-next-software-development-project/)

[Software Documentation Best Practices [With Examples] helpjuice-logo-0307896d1acd18c6a7f52c4256467fb6ca1007315c373af21357496e9ceb49e2](<https://helpjuice.com/blog/software-documentation>)

[Software Documentation Types and Best Practices | by AltexSoft Inc | Prototypr](https://blog.prototypr.io/software-documentation-types-and-best-practices-1726ca595c7f)

[Prepare the documentation for successful software project development](https://upplabs.com/blog/how-to-prepare-the-documentation-for-successful-software-project-development/)

[How to Write Technical Documentation With Empathy | by Edward Huang | Jan, 2023 | Better Programming](https://betterprogramming.pub/how-to-write-technical-documentation-with-empathy-f321104746f3)
