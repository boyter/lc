## How to contribute to licensechecker (lc)

#### **Did you find a bug?**

* **Ensure the bug was not already reported** by searching on GitHub under [Issues](https://github.com/boyter/lc/issues).

* If you're unable to find an open issue addressing the problem, [open a new one](https://github.com/boyter/lc/issues/new). Be sure to include a **title and clear description**, as much relevant information as possible, and a **code sample** or an **executable test case** demonstrating the expected behavior that is not occurring.

#### **Running the checks**

* Run `./check.sh` before pushing: formatting, vet, lint, tests, accuracy
  and cross builds. The tests include the CLI invariant checks over a
  generated messy tree; the same checks over any real folder run by hand
  with `./scripts/clicheck.sh DIR...`. It also validates the SPDX output (`-f spdx`,
  `-f spdx-json`) with the official SPDX tools when docker is found —
  the tools run in a pinned Docker container, so nothing is installed on
  the host. Without docker the SPDX step prints
  "SKIPPED: spdx (docker not found)" and the rest of the checks carry
  on. CI runs the same script.

#### **Did you write a patch that fixes a bug?**

* Open a new GitHub pull request with the patch.

* Ensure the PR description clearly describes the problem and solution. Include the relevant issue number if applicable.

* Before submitting, please specify that you explicitly licence your contribution under AGPL-3.0-only.

* If you include compatible code from a third party source with an alternate license please add a SPDX tag to indicate this.


#### **Always remember**

* Do as Bill and Ted and be excellent to each other.

Thanks!
