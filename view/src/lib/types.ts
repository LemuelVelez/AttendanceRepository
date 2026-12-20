export type User = {
  id: number
  email: string
  role: "admin"
  createdAt: string
  updatedAt: string
}

export type WorkbookSheet = {
  name: string
  headers: string[]
  rows: Record<string, string>[]
}

export type SchoolYearRecord = {
  id: string
  name: string
  semester: "first_semester" | "second_semester"
  starts_at: string
  ends_at: string
  is_active: boolean
}

export type UploadRecord = {
  source: "upload" | "scanner"
  id: string
  originalName: string
  representativeName: string
  college: string
  uploadedAt: string
  eventAt: string | null
  schoolYear: string
  schoolYearId: string
  semester: string
  updatedAt: string
  sizeBytes: number
  sheetCount: number
  rowCount: number
  deletionRequested: boolean
  penalyzeStatus: "untracked" | "pending" | "uploaded" | "outdated"
  penalyzeMarkedPendingAt: string | null
  penalyzeUploadedAt: string | null
  penalyzeImportId: string | null
  penalyzeUploadedBy: string
}

export type RepositoryDeleteRequest = {
  id: number
  uploadId: string
  requesterName: string
  requesterOffice: string
  originalName: string
  college: string
  uploadedAt: string
  reason: string
  status: "pending" | "rejected" | "completed"
  requestedAt: string
  reviewedAt: string | null
  reviewedByUserId: number | null
}

export type UploadDetail = {
  upload: UploadRecord
  sheets: WorkbookSheet[]
}

export type PreviewRecord = {
  id: string
  originalName: string
  representativeName: string
  college: string
  sizeBytes: number
  createdAt: string
  sheetCount: number
  rowCount: number
  sheets: WorkbookSheet[]
}
