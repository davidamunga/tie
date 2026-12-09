---
tie: patch
---

Fix: on Windows, `tie icons import` failed with "The system cannot find the path specified" when `icons/` didn't exist yet. It now creates the folder.
