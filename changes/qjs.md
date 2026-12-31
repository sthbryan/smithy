### Fixed

- The programs agents run with `run_code` use a newer engine (QuickJS-ng, through qjs 0.2) with several memory errors fixed, and see no files at all.
- A program that throws an error in `run_code` can no longer stop Smithy itself.
