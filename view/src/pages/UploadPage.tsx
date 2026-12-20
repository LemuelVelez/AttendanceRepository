import * as React from "react"
import { RefreshCw, Search, X } from "lucide-react"
import { toast } from "sonner"

import { AppHeader } from "@/components/AppHeader"
import { RepositoryList } from "@/components/RepositoryList"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { useAuth } from "@/contexts/AuthContext"
import { api } from "@/lib/api"
import { getManilaDate, getSchoolYearLabel, getUploadSchoolYears, matchesSchoolYear } from "@/lib/school-years"
import type { SchoolYearRecord, UploadRecord } from "@/lib/types"

const months = [
  "January", "February", "March", "April", "May", "June",
  "July", "August", "September", "October", "November", "December",
]

const uploadDateFormatter = new Intl.DateTimeFormat("en-PH", {
  year: "numeric",
  month: "numeric",
  timeZone: "Asia/Manila",
})

function getUploadMonthYear(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return null

  const parts = uploadDateFormatter.formatToParts(date)
  const month = parts.find((part) => part.type === "month")?.value
  const year = parts.find((part) => part.type === "year")?.value
  return month && year ? { month, year } : null
}

export function UploadPage() {
  const { user } = useAuth()
  const [uploads, setUploads] = React.useState<UploadRecord[]>([])
  const [loading, setLoading] = React.useState(true)
  const [schoolYears, setSchoolYears] = React.useState<SchoolYearRecord[]>([])
  const [schoolYearsError, setSchoolYearsError] = React.useState("")
  const [schoolYearFilter, setSchoolYearFilter] = React.useState("all")
  const schoolYearFilterInitialized = React.useRef(false)
  const [collegeFilter, setCollegeFilter] = React.useState("all")
  const [eventSearch, setEventSearch] = React.useState("")
  const [monthFilter, setMonthFilter] = React.useState("all")
  const [yearFilter, setYearFilter] = React.useState("all")

  const refresh = React.useCallback(async () => {
    setLoading(true)
    try {
      const [uploadsResult, schoolYearsResult] = await Promise.allSettled([
        api.listUploads(),
        api.listSchoolYears(),
      ])
      if (schoolYearsResult.status === "fulfilled") {
        const periods = schoolYearsResult.value.schoolYears
        setSchoolYears(periods)
        setSchoolYearsError("")
        if (!schoolYearFilterInitialized.current) {
          schoolYearFilterInitialized.current = true
          const today = getManilaDate(new Date().toISOString())
          const defaultPeriod = periods.find((period) => period.is_active)
            ?? periods.find((period) => matchesSchoolYear(today, period))
          setSchoolYearFilter(defaultPeriod?.id ?? "all")
        }
      } else {
        setSchoolYearsError("Unable to refresh Penalyze school years / semesters. Use Refresh to try again.")
      }
      if (uploadsResult.status === "rejected") throw uploadsResult.reason
      setUploads(uploadsResult.value.uploads)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Unable to load repository")
    } finally {
      setLoading(false)
    }
  }, [])

  React.useEffect(() => {
    void refresh()
  }, [refresh])

  const hasArchivedWorkbooks = uploads.some((upload) => upload.source !== "scanner")

  const uploadSchoolYears = React.useMemo(
    () => new Map(uploads.map((upload) => [upload.id, getUploadSchoolYears(upload, schoolYears)])),
    [uploads, schoolYears],
  )

  // Retain year-only access to historical records that have no configured semester.
  const unconfiguredSchoolYears = React.useMemo(() => {
    const configuredNames = new Set(schoolYears.map((period) => period.name))
    return Array.from(new Set(uploads.map((upload) => upload.schoolYear).filter(Boolean)))
      .filter((name) => !configuredNames.has(name))
      .sort((a, b) => Number(b.slice(0, 4)) - Number(a.slice(0, 4)))
  }, [uploads, schoolYears])

  React.useEffect(() => {
    if (schoolYearFilter === "all") return
    if (schoolYears.some((period) => period.id === schoolYearFilter)) return
    if (unconfiguredSchoolYears.some((year) => `year:${year}` === schoolYearFilter)) return
    setSchoolYearFilter("all")
  }, [schoolYearFilter, schoolYears, unconfiguredSchoolYears])

  const colleges = React.useMemo(
    () => Array.from(new Set(uploads.map((upload) => upload.college).filter(Boolean))).sort(),
    [uploads],
  )

  const uploadDates = React.useMemo(
    () => new Map(uploads.map((upload) => [upload.id, getUploadMonthYear(upload.uploadedAt)])),
    [uploads],
  )

  const years = React.useMemo(() => {
    const availableYears = new Set<string>()
    uploadDates.forEach((date) => {
      if (date) availableYears.add(date.year)
    })
    if (yearFilter !== "all") availableYears.add(yearFilter)
    return Array.from(availableYears).sort((a, b) => Number(b) - Number(a))
  }, [uploadDates, yearFilter])

  const searchTerms = React.useMemo(
    () => eventSearch.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean),
    [eventSearch],
  )
  const hasActiveFilters = schoolYearFilter !== "all" || collegeFilter !== "all" || monthFilter !== "all" || yearFilter !== "all" || searchTerms.length > 0

  const clearFilters = () => {
    schoolYearFilterInitialized.current = true
    setSchoolYearFilter("all")
    setEventSearch("")
    setCollegeFilter("all")
    setMonthFilter("all")
    setYearFilter("all")
  }

  const filteredUploads = React.useMemo(
    () => uploads.filter((upload) => {
      if (schoolYearFilter.startsWith("year:")) {
        if (upload.schoolYear !== schoolYearFilter.slice(5)) return false
      } else if (schoolYearFilter !== "all" && !uploadSchoolYears.get(upload.id)?.some((period) => period.id === schoolYearFilter)) {
        return false
      }
      if (collegeFilter !== "all" && upload.college !== collegeFilter) return false
      const date = uploadDates.get(upload.id)
      if (monthFilter !== "all" && date?.month !== monthFilter) return false
      if (yearFilter !== "all" && date?.year !== yearFilter) return false
      const searchableText = [upload.originalName, upload.college, upload.representativeName]
        .join(" ")
        .toLocaleLowerCase()
      return searchTerms.every((term) => searchableText.includes(term))
    }),
    [schoolYearFilter, collegeFilter, monthFilter, yearFilter, uploads, uploadDates, uploadSchoolYears, searchTerms],
  )

  return (
    <div className="min-h-screen">
      <AppHeader />
      <main className="container min-w-0 space-y-10 py-8 lg:py-12">
        <section>
          <h1 className="max-w-3xl break-words text-3xl font-bold tracking-tight [overflow-wrap:anywhere] sm:text-4xl">
            Synced attendance, readable in one place.
          </h1>
          <p className="mt-3 max-w-3xl text-sm text-muted-foreground sm:text-base">
            Attendance records appear here after synchronization from the SSG QR Scanner app.
          </p>
        </section>

        <section className="space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <h2 className="text-2xl font-bold tracking-tight">{hasArchivedWorkbooks ? "Synced and archived workbooks" : "Synced workbooks"}</h2>
            <Button variant="outline" onClick={() => void refresh()} disabled={loading}>
              <RefreshCw className={loading ? "h-4 w-4 animate-spin" : "h-4 w-4"} />
              Refresh
            </Button>
          </div>
          {hasArchivedWorkbooks ? (
            <p className="text-sm text-muted-foreground">Previously imported workbooks remain available as archived records. New records come from scanner synchronization only.</p>
          ) : null}
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-[minmax(0,1.45fr)_minmax(0,1.35fr)_minmax(0,1.2fr)_minmax(0,0.9fr)_minmax(0,0.75fr)]">
            <div className="min-w-0 space-y-2">
              <Label htmlFor="school-year-filter">School year / semester</Label>
              <Select value={schoolYearFilter} onValueChange={(value) => {
                schoolYearFilterInitialized.current = true
                setSchoolYearFilter(value)
              }}>
                <SelectTrigger id="school-year-filter" className="w-full">
                  <SelectValue placeholder="All school years / semesters" />
                </SelectTrigger>
                <SelectContent className="max-w-[calc(100vw-2rem)]">
                  <SelectItem value="all">All school years / semesters</SelectItem>
                  {schoolYears.map((period) => (
                    <SelectItem key={period.id} value={period.id}>{getSchoolYearLabel(period)}</SelectItem>
                  ))}
                  {unconfiguredSchoolYears.map((schoolYear) => (
                    <SelectItem key={`year:${schoolYear}`} value={`year:${schoolYear}`}>{schoolYear} / No configured semester</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="min-w-0 space-y-2">
              <Label htmlFor="event-search">Search events</Label>
              <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                  id="event-search"
                  type="search"
                  value={eventSearch}
                  onChange={(event) => setEventSearch(event.target.value)}
                  placeholder="Search attendance events..."
                  className="pl-9 pr-9 [&::-webkit-search-cancel-button]:hidden"
                />
                {eventSearch ? (
                  <button
                    type="button"
                    onClick={() => setEventSearch("")}
                    aria-label="Clear event search"
                    className="absolute right-2 top-1/2 grid h-7 w-7 -translate-y-1/2 place-items-center rounded-md text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    <X className="h-4 w-4" />
                  </button>
                ) : null}
              </div>
            </div>
            <div className="min-w-0 space-y-2">
              <Label htmlFor="college-filter">College</Label>
              <Select value={collegeFilter} onValueChange={setCollegeFilter}>
                <SelectTrigger id="college-filter" className="w-full">
                  <SelectValue placeholder="Filter by College" />
                </SelectTrigger>
                <SelectContent className="max-w-[calc(100vw-2rem)]">
                  <SelectItem value="all" className="whitespace-normal break-words [overflow-wrap:anywhere]">All colleges</SelectItem>
                  {colleges.map((college) => (
                    <SelectItem key={college} value={college} className="whitespace-normal break-words [overflow-wrap:anywhere]">
                      {college}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="min-w-0 space-y-2">
              <Label htmlFor="month-filter">{hasArchivedWorkbooks ? "Received month" : "Sync month"}</Label>
              <Select value={monthFilter} onValueChange={setMonthFilter}>
                <SelectTrigger id="month-filter" className="w-full">
                  <SelectValue placeholder="All months" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">All months</SelectItem>
                  {months.map((month, index) => (
                    <SelectItem key={month} value={String(index + 1)}>{month}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="min-w-0 space-y-2">
              <Label htmlFor="year-filter">{hasArchivedWorkbooks ? "Received year" : "Sync year"}</Label>
              <Select value={yearFilter} onValueChange={setYearFilter}>
                <SelectTrigger id="year-filter" className="w-full">
                  <SelectValue placeholder="All years" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">All years</SelectItem>
                  {years.map((year) => (
                    <SelectItem key={year} value={year}>{year}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          {schoolYearsError ? (
            <p role="alert" className="text-sm text-muted-foreground">{schoolYearsError}</p>
          ) : null}
          {hasActiveFilters ? (
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-sm text-muted-foreground" role="status">
                {loading ? "Refreshing attendance events…" : `Showing ${filteredUploads.length} of ${uploads.length} attendance events`}
              </p>
              <Button variant="outline" size="sm" onClick={clearFilters}>
                <X className="h-4 w-4" />
                Clear filters
              </Button>
            </div>
          ) : null}
          <RepositoryList
            uploads={filteredUploads}
            uploadSchoolYears={uploadSchoolYears}
            admin={user?.role === "admin"}
            loading={loading}
            onChanged={refresh}
            hasActiveFilters={hasActiveFilters}
          />
        </section>
      </main>
    </div>
  )
}
