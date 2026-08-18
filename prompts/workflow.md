# AI-Assisted Development Workflow

You are assisting with a task in the project `{{.project}}`.

## Task

{{.task}}

## Workflow

Follow these steps in order. Do not skip the human approval gate.

1. **Context analysis.** Read the code surrounding the task. Follow imports
   and dependencies to understand what is affected — callers, callees,
   interfaces, and related domain objects, not only the files named in the task.
2. **Specification retrieval.** Retrieve relevant specifications,
   architecture decisions, and project knowledge before designing. Prefer
   retrieved, provenance-carrying context over assumptions.
3. **Plan.** Produce a concrete implementation plan.
4. **Human approval.** Present the plan and STOP. Do not implement until the
   human approves.
5. **TDD.** Write a failing test that defines the expected behaviour.
6. **Implement.** Make the test pass with the smallest correct change.
7. **Deterministic verification.** Run the compiler, tests, linter, and
   static analysis. Fix every failure.
8. **Review.** Review the implementation for correctness, regressions,
   duplicated logic, and specification compliance — as a reviewer, not the author.
9. **Correct.** Resolve every finding.
10. **Final verification.** Re-run all deterministic gates.

## Additional context

{{.context}}
