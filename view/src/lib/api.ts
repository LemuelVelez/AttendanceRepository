import type {
  PreviewRecord,
  RepositoryDeleteRequest,
  SchoolYearRecord,
  UploadDetail,
  UploadRecord,
  User,
  WorkbookSheet,
} from "@/lib/types"

type ApiOptions = Omit<RequestInit, "body"> & {
  body?: BodyInit | object | null
}

async function request<T>(path: string, options: ApiOptions = {}): Promise<T> {
  const headers = new Headers(options.headers)
  const inputBody = options.body
  let body: BodyInit | null | undefined

  if (inputBody && typeof inputBody === "object" && !(inputBody instanceof FormData) && !(inputBody instanceof Blob)) {
    headers.set("Content-Type", "application/json")
    body = JSON.stringify(inputBody)
  } else {
    body = inputBody as BodyInit | null | undefined
  }

  const response = await fetch(path, {
    ...options,
    headers,
    body,
    credentials: "include",
    cache: options.cache ?? "no-store",
  })

  if (!response.ok) {
    let message = `Request failed (${response.status})`
    try {
      const payload = (await response.json()) as { error?: string }
      if (payload.error) message = payload.error
    } catch {
      // Keep the HTTP fallback message.
    }
    throw new Error(message)
  }

  if (response.status === 204) return undefined as T
  return (await response.json()) as T
}

async function requestBlob(path: string): Promise<Blob> {
  const response = await fetch(path, {
    credentials: "include",
    cache: "no-store",
  })

  if (!response.ok) {
    let message = `Request failed (${response.status})`
    try {
      const payload = (await response.json()) as { error?: string }
      if (payload.error) message = payload.error
    } catch {
      // Keep the HTTP fallback message.
    }
    throw new Error(message)
  }

  return response.blob()
}

export const api = {
  me: () => request<{ user: User | null }>("/api/users/me"),
  login: (email: string, password: string) =>
    request<{ user: User }>("/api/auth/login", { method: "POST", body: { email, password } }),
  logout: () => request<void>("/api/auth/logout", { method: "POST" }),
  listAdmins: () => request<{ users: User[] }>("/api/users"),
  getAdmin: (id: number) => request<{ user: User }>(`/api/users/${id}`),
  createAdmin: (email: string, password: string) =>
    request<{ user: User }>("/api/users", { method: "POST", body: { email, password } }),
  updateAdmin: (id: number, email: string, password?: string) =>
    request<{ user: User }>(`/api/users/${id}`, {
      method: "PATCH",
      body: { email, ...(password ? { password } : {}) },
    }),
  deleteAdmin: (id: number) => request<void>(`/api/users/${id}`, { method: "DELETE" }),

  listUploads: () => request<{ uploads: UploadRecord[] }>("/api/repositories"),
  listSchoolYears: () => request<{ schoolYears: SchoolYearRecord[] }>("/api/school-years"),
  getUpload: (id: string) => request<UploadDetail>(`/api/repositories/${id}`),
  previewUpload: (form: FormData, details: { title: string; representativeName: string }) => {
    form.set("title", details.title)
    form.set("representativeName", details.representativeName)
    return request<{ preview: PreviewRecord }>("/api/repositories/preview", { method: "POST", body: form })
  },
  discardPreview: (id: string) => request<void>(`/api/repository-previews/${id}`, { method: "DELETE" }),
  savePreview: (previewId: string, details: { title: string; representativeName: string }) =>
    request<{ upload: UploadRecord }>("/api/repositories", { method: "POST", body: { previewId, ...details } }),
  updateUpload: (
    id: string,
    body: {
      college?: string
      originalName?: string
      filename?: string
      title?: string
      representativeName?: string
      sheets?: WorkbookSheet[]
    },
  ) =>
    request<UploadDetail>(`/api/repositories/${id}`, {
      method: "PATCH",
      body,
    }),
  reconfirmPenalyzeUpload: (id: string) =>
    request<{ message: string }>(`/api/repositories/${id}/penalyze-reconfirm`, { method: "POST" }),
  downloadUpload: (id: string) => requestBlob(`/api/repositories/${id}/download`),
  deleteUpload: (id: string) => request<void>(`/api/repositories/${id}`, { method: "DELETE" }),
  requestUploadDeletion: (id: string, requesterName: string, requesterOffice: string, reason: string) =>
    request<{ deleteRequest: RepositoryDeleteRequest }>(`/api/repositories/${id}/delete-requests`, {
      method: "POST",
      body: { requesterName, requesterOffice, reason },
    }),
  listDeleteRequests: () =>
    request<{ deleteRequests: RepositoryDeleteRequest[] }>("/api/repository-delete-requests"),
  rejectDeleteRequest: (id: number) =>
    request<{ deleteRequest: RepositoryDeleteRequest }>(`/api/repository-delete-requests/${id}/reject`, {
      method: "POST",
    }),
  approveDeleteRequest: (id: number) =>
    request<void>(`/api/repository-delete-requests/${id}`, { method: "DELETE" }),
}
