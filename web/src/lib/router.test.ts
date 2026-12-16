import test from "node:test"
import assert from "node:assert/strict"
import { parseRoute, routeToPath } from "./router.ts"

test("parseRoute resolves all known application paths", () => {
  assert.deepEqual(parseRoute("/"), { page: "launch" })
  assert.deepEqual(parseRoute("/launch/"), { page: "launch" })
  assert.deepEqual(parseRoute("/jobs"), { page: "jobs", jobID: null })
  assert.deepEqual(parseRoute("/jobs/52"), { page: "jobs", jobID: 52 })
  assert.deepEqual(parseRoute("/jobs/52/"), { page: "jobs", jobID: 52 })
  assert.deepEqual(parseRoute("/jobs/not-a-number"), { page: "jobs", jobID: null })
  assert.deepEqual(parseRoute("/journal"), { page: "journal" })
  assert.deepEqual(parseRoute("/articles"), { page: "journal" })
  assert.deepEqual(parseRoute("/articles/64"), { page: "article", articleID: 64 })
  assert.deepEqual(parseRoute("/articles/0"), { page: "journal" })
  assert.deepEqual(parseRoute("/contexts"), { page: "contexts" })
  assert.deepEqual(parseRoute("/unknown/path"), { page: "launch" })
})

test("routeToPath serializes routes consistently and round-trips", () => {
  const routes = [
    { page: "launch" as const },
    { page: "jobs" as const, jobID: null },
    { page: "jobs" as const, jobID: 52 },
    { page: "journal" as const },
    { page: "article" as const, articleID: 64 },
    { page: "contexts" as const },
  ]
  for (const r of routes) {
    assert.deepEqual(parseRoute(routeToPath(r)), r)
  }
  assert.equal(routeToPath({ page: "launch" }), "/")
  assert.equal(routeToPath({ page: "jobs", jobID: 52 }), "/jobs/52")
  assert.equal(routeToPath({ page: "article", articleID: 64 }), "/articles/64")
})
