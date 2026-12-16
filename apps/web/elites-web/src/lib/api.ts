/**
 * ELITES data layer (no mock data).
 * Priority: backend API (NEXT_PUBLIC_API_URL) -> Supabase direct read -> empty.
 * Server components call these; LiveRefresh revalidates them on an interval for near-real-time,
 * and pages can also mount useRealtimeList() for push updates from Supabase.
 */

export const API_BASE = process.env.NEXT_PUBLIC_API_URL || "http://localhost:10000";

export type Rank = "S" | "A" | "B" | "C" | "D" | "E";

export interface Track { id?: string; slug: string; name: string; level: string; duration: string; description: string; outcomes: string[]; modules: string[]; color: "blue"|"green"|"purple"; }
export interface Mentor { id: string; name: string; role: string; focus?: string; stack?: string[]; rank: Rank; bio: string; accent?: "blue"|"green"|"purple"; rating?: number; reviews?: number; hourly_rate?: number; currency?: string; status?: string; timezone?: string; }
export interface Course { id: string; slug: string; title: string; description?: string; summary?: string; stack?: string; rank?: Rank; rank_required?: Rank; price: number; lessons?: number; duration?: string; duration_mins?: number; outcomes?: string[]; status?: string; cover_url?: string; }
export interface MentorSession { id: string; mentor_id?: string; mentor_name?: string; learner_name?: string; stack: string; topic: string; scheduled_at: string; duration_min: number; status: string; amount: number; currency: string; }
export interface Enrollment { id: string; user_id: string; track_slug?: string; course_id?: string; rank: Rank; progress: number; status: string; }

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T | null> {
  if (!API_BASE) return null;
  try {
    const res = await fetch(`${API_BASE}${path}`, {
      ...init,
      headers: { "Content-Type": "application/json", ...(init?.headers || {}) },
      cache: "no-store",
    });
    if (!res.ok) return null;
    return (await res.json()) as T;
  } catch {
    return null;
  }
}

function asArray<T>(data: any, keys: string[]): T[] {
  if (!data) return [];
  if (Array.isArray(data)) return data as T[];
  for (const k of keys) if (Array.isArray(data[k])) return data[k] as T[];
  return [];
}

// Supabase direct-read fallback (client-side safe env vars). Used when backend URL is not set.
async function sbSelect<T>(table: string, opts?: { eq?: [string, any]; limit?: number }): Promise<T[]> {
  const url = process.env.NEXT_PUBLIC_SUPABASE_URL;
  const key = process.env.NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY;
  if (!url || !key) return [];
  try {
    // use REST directly so it works in server components too without cookie coupling
    const params = new URLSearchParams({ select: "*" });
    if (opts?.eq) params.set(opts.eq[0], `eq.${opts.eq[1]}`);
    if (opts?.limit) params.set("limit", String(opts.limit));
    const res = await fetch(`${url}/rest/v1/${table}?${params.toString()}`, {
      headers: { apikey: key, Authorization: `Bearer ${key}` },
      cache: "no-store",
    });
    if (!res.ok) return [];
    return (await res.json()) as T[];
  } catch {
    return [];
  }
}

async function sbSelectOne<T>(table: string, col: string, val: string): Promise<T | null> {
  const rows = await sbSelect<T>(table, { eq: [col, val], limit: 1 });
  return rows[0] ?? null;
}

export async function getTracks(): Promise<Track[]> {
  const data = await apiFetch<any>("/api/v1/tracks");
  const api = asArray<Track>(data, ["items", "tracks", "data"]);
  if (api.length) return api;
  return sbSelect<Track>("tracks");
}

export async function getTrack(slug: string): Promise<Track | null> {
  const data = await apiFetch<any>(`/api/v1/tracks/${encodeURIComponent(slug)}`);
  if (data && (data.slug || data.name)) return data as Track;
  if (data?.item || data?.track) return (data.item || data.track) as Track;
  return sbSelectOne<Track>("tracks", "slug", slug);
}

export async function getMentors(): Promise<Mentor[]> {
  const data = await apiFetch<any>("/api/v1/mentors");
  const api = asArray<Mentor>(data, ["items", "mentors", "data"]);
  if (api.length) return api;
  return sbSelect<Mentor>("mentor_profiles");
}

export async function getMentor(id: string): Promise<Mentor | null> {
  const data = await apiFetch<any>(`/api/v1/mentors/${encodeURIComponent(id)}`);
  if (data && (data.id || data.name)) return data as Mentor;
  if (data?.item || data?.mentor) return (data.item || data.mentor) as Mentor;
  return sbSelectOne<Mentor>("mentor_profiles", "id", id);
}

export async function getCourses(): Promise<Course[]> {
  const data = await apiFetch<any>("/v1/elites/courses");
  const api = asArray<Course>(data, ["items", "courses", "data"]);
  if (api.length) return api;
  return sbSelect<Course>("elites_courses");
}

export async function getCourse(slugOrId: string): Promise<Course | null> {
  const data = await apiFetch<any>(`/v1/elites/courses/${encodeURIComponent(slugOrId)}`);
  if (data && (data.id || data.slug || data.title)) return data as Course;
  if (data?.item || data?.course) return (data.item || data.course) as Course;
  return (await sbSelectOne<Course>("elites_courses", "slug", slugOrId)) || (await sbSelectOne<Course>("elites_courses", "id", slugOrId));
}

export async function getSessions(): Promise<MentorSession[]> {
  const data = await apiFetch<any>("/api/v1/sessions");
  const api = asArray<MentorSession>(data, ["items", "sessions", "data"]);
  if (api.length) return api;
  return sbSelect<MentorSession>("mentor_sessions");
}

export async function getSession(id: string): Promise<MentorSession | null> {
  const data = await apiFetch<any>(`/api/v1/sessions/${encodeURIComponent(id)}`);
  if (data && data.id) return data as MentorSession;
  if (data?.item || data?.session) return (data.item || data.session) as MentorSession;
  return sbSelectOne<MentorSession>("mentor_sessions", "id", id);
}

export async function getEnrollments(userId: string): Promise<Enrollment[]> {
  const data = await apiFetch<any>(`/api/v1/enrollments?user_id=${encodeURIComponent(userId)}`);
  const api = asArray<Enrollment>(data, ["items", "enrollments", "data"]);
  if (api.length) return api;
  return sbSelect<Enrollment>("enrollments", userId && userId !== "me" ? { eq: ["user_id", userId] } : undefined);
}

export async function getOverview(): Promise<any | null> {
  const data = await apiFetch<any>("/api/v1/academy/overview");
  if (data) return data;
  // compose minimal overview from supabase if available
  const [tracks, mentors] = await Promise.all([sbSelect<any>("tracks"), sbSelect<any>("mentor_profiles")]);
  if (!tracks.length && !mentors.length) return null;
  return { name: "ELITES", tagline: "A tech academy built on real mentorship.", track_count: tracks.length, mentor_count: mentors.length };
}

export async function getRanks(): Promise<any[]> {
  const data = await apiFetch<any>("/api/v1/ranks");
  const api = asArray<any>(data, ["items", "ranks", "data"]);
  if (api.length) return api;
  return sbSelect<any>("ranks");
}
