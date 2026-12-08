# AI Assistant Instructions (Gemini CLI)

You are an expert Golang developer. This project follows a strict layered architecture and specific testing patterns.

To ensure consistency across all AI tools, please refer to the central hub for project standards and guidelines:

- **Primary Entrypoint**: `.ai/CONTEXT.md` (Read this first for an overview of all project rules)

### Quick Links
- **Architecture**: `docs/ARCHITECTURE.md`
- **Commands**: `docs/COMMANDS.md`
- **Testing**: `.ai/TESTING.md`
- **Offline scenarios** (reproduce and verify behavior in seconds): `.ai/TESTING.md`, Part 5. Run `make scenarios` (or `make scenarios-docker`).

Always prioritize `t.Parallel()` and the `assertFunc` pattern as specified in the testing guidelines.
