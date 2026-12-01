## Installing tools from apt

**When you need a tool and apt has it, install it and use it, without stopping to ask:**
`sudo apt-get update && sudo apt-get install -y <package>`. The sandbox is a machine of its own, and apt's packages come signed
from the repositories it is already configured with.

- Only from the repositories already configured: don't add a repository, a signing key or a PPA, and don't install tools with
  `curl | sh`, npm, pip, cargo, `go install` or any other installer, unless the user has said you may. Those have carried
  malicious packages, so they are the user's to allow: they say so in the profile's own instructions file
  (`~/.vibe/profiles/<profile>/agent-instructions.md` on their machine, not this feature's file of the same name).
- This is for tools you use. The project's own dependencies are installed the way the project installs them (its package
  manager and lock file), as part of the work.
- Tell the user what you installed when you report what you did: anything installed by hand is gone when the sandbox is
  rebuilt. If a tool is needed again and again, suggest adding it to the sandbox's profile.
- If apt can't reach a package (the network policy blocks the host), say so and ask the user to allow it; don't work around it.
