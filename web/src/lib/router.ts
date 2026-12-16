export type AppRoute =
  | { page: "launch" }
  | { page: "jobs"; jobID: number | null }
  | { page: "journal" }
  | { page: "article"; articleID: number }
  | { page: "contexts" }

export function parseRoute(pathname: string): AppRoute {
  const clean = pathname.replace(/\/+$/, "") || "/"
  const parts = clean.split("/").filter(Boolean)

  if (parts.length === 0 || parts[0] === "launch") {
    return { page: "launch" }
  }
  if (parts[0] === "jobs") {
    const id = parts[1] ? Number.parseInt(parts[1], 10) : NaN
    return { page: "jobs", jobID: Number.isFinite(id) && id > 0 ? id : null }
  }
  if (parts[0] === "articles") {
    const id = parts[1] ? Number.parseInt(parts[1], 10) : NaN
    if (Number.isFinite(id) && id > 0) {
      return { page: "article", articleID: id }
    }
    return { page: "journal" }
  }
  if (parts[0] === "journal") {
    return { page: "journal" }
  }
  if (parts[0] === "contexts") {
    return { page: "contexts" }
  }
  return { page: "launch" }
}

export function routeToPath(route: AppRoute): string {
  switch (route.page) {
    case "launch":
      return "/"
    case "jobs":
      return route.jobID ? `/jobs/${route.jobID}` : "/jobs"
    case "journal":
      return "/journal"
    case "article":
      return `/articles/${route.articleID}`
    case "contexts":
      return "/contexts"
  }
}
