// Hands a limit of the member's subscription to Tally when Claude Code reports that it changed.
// Only a changed one: the others of an event can be older than what another session has reported since.
let last = []

export const register = on => {
  on("session.measure", async ($, e, next) => {
    const changed = e.rateLimits.filter(l =>
      !last.some(o => o.kind === l.kind && o.percentUsed === l.percentUsed && o.resetsAt === l.resetsAt))
    last = e.rateLimits
    if (changed.length > 0) {
      try {
        await $.process.run([`${$.plugin.root}/bin/tally`, "hook", "Limits"], { stdin: JSON.stringify(changed), timeoutMs: 10000 })
      } catch {
        // The limit is handed on when it changes next. The turn goes on.
      }
    }
    return next(e)
  })
}
