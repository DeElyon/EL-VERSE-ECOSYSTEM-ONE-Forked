import { NextResponse } from "next/server";
import { createSupabaseServerClient } from "@elverse/shared-supabase/server";

export const runtime = "nodejs";

const RANKS = `ELITES rank system (lowest to highest): E (New learner, foundations), D (Beginner+, basics and consistency), C (Intermediate, builds with guidance), B (Proficient, real projects), A (Advanced, solves hard problems, mentors others), S (Top performer, professional standard, leads and ships).`;
const TRACKS = `Tracks: Frontend Engineering (E-A, 16w, HTML/CSS/JS/React), Backend Engineering (E-A, 18w, APIs/databases/auth), Fullstack Builder (D-S, 24w, end-to-end), Mobile Development (E-A, 16w), Data & AI Foundations (D-S, 20w, Python/ML/LLMs), DevOps & Cloud (C-S, 14w, Linux/CI-CD/containers/cloud).`;
const SYSTEM = `You are Mentor AI, the learning companion for ELITES, a tech academy. ${RANKS} ${TRACKS}
Your job: help learners understand concepts, get unstuck, choose a track, and plan how to rank up. Be warm, clear, practical, and honest. Give concrete next steps. Keep answers focused and readable. Do not invent fake statistics, prices, or guarantees. When asked about rank-ups, emphasize real projects, mentor review, and consistency.`;
const maxRequestBytes = 12_000;
const requestsPerMinute = 8;
const buckets = new Map<string, { count: number; resetAt: number }>();

function localReply(message: string): string {
  const q = message.toLowerCase();
  if (q.match(/start|begin|new|e rank/)) return "Start at E rank: pick one track, learn the foundations, and build one small thing every week. Consistency beats speed. Tell me which track interests you and I’ll map your first two weeks.";
  if (q.match(/rank|c to b|promot/)) return "To move up a rank, ship real projects, explain your decisions, and show consistency. Ask a mentor for a review when you have work you’re proud of — rank-ups come from demonstrated skill.";
  if (q.match(/frontend/)) return "Frontend path: HTML/CSS foundations → JavaScript → React → accessibility/performance/testing. Build something real at every step.";
  if (q.match(/backend/)) return "Backend path: one language well → APIs & databases → auth/validation/testing → deployment. Build small services that solve real problems.";
  return "Good question. Break it into a small goal, take the next concrete step, and build something real. Tell me your track and rank for a specific plan.";
}

export async function POST(req: Request) {
  try {
    if (!req.headers.get("content-type")?.toLowerCase().startsWith("application/json")) {
      return NextResponse.json({ error: "Send a JSON request." }, { status: 415 });
    }
    const declaredLength = Number(req.headers.get("content-length"));
    if (Number.isFinite(declaredLength) && declaredLength > maxRequestBytes) {
      return NextResponse.json({ error: "Request is too large." }, { status: 413 });
    }
    const raw = await readBoundedBody(req, maxRequestBytes);
    const body: unknown = JSON.parse(raw);
    if (!body || typeof body !== "object" || Array.isArray(body)) {
      return NextResponse.json({ error: "Send a valid message." }, { status: 400 });
    }
    const input = body as { message?: unknown; history?: unknown };
    if (typeof input.message !== "string" || input.message.trim().length < 1 || input.message.length > 2000) {
      return NextResponse.json({ error: "Message must be between 1 and 2000 characters." }, { status: 400 });
    }
    const message = input.message.trim();
    const history = Array.isArray(input.history) ? input.history.slice(-8) : [];

    const supabase = await createSupabaseServerClient();
    const { data: { user }, error } = await supabase.auth.getUser();
    if (error || !user) return NextResponse.json({ error: "Sign in to use Mentor AI." }, { status: 401 });
    if (!allowRequest(user.id, Date.now())) {
      return NextResponse.json({ error: "You have reached the Mentor AI limit. Try again in a minute." }, {
        status: 429,
        headers: { "Retry-After": "60" },
      });
    }

    const apiKey = process.env.OPENAI_API_KEY;
    const model = process.env.MENTOR_AI_MODEL || "gpt-4o-mini";

    if (apiKey) {
      const messages = [
        { role: "system", content: SYSTEM },
        ...history
          .filter((m: any) => m && (m.role === "user" || m.role === "assistant") && typeof m.content === "string")
          .map((m: any) => ({ role: m.role, content: m.content.slice(0, 2000) })),
        { role: "user", content: message },
      ];

      const res = await fetch("https://api.openai.com/v1/chat/completions", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${apiKey}`,
        },
        body: JSON.stringify({ model, messages, temperature: 0.4, max_tokens: 500 }),
      });

      if (res.ok) {
        const data = await res.json();
        const reply = data?.choices?.[0]?.message?.content?.trim();
        if (reply) return NextResponse.json({ reply, source: "model" });
      }
    }

    return NextResponse.json({ reply: localReply(message), source: "local" });
  } catch (error) {
    if (error instanceof RangeError) {
      return NextResponse.json({ error: "Request is too large." }, { status: 413 });
    }
    return NextResponse.json({ error: "Mentor AI is unavailable. Try again later." }, { status: 503 });
  }
}

async function readBoundedBody(req: Request, maxBytes: number): Promise<string> {
  if (!req.body) throw new Error("Missing body");
  const reader = req.body.getReader();
  const chunks: Uint8Array[] = [];
  let total = 0;
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    total += value.byteLength;
    if (total > maxBytes) {
      await reader.cancel();
      throw new RangeError("Request is too large");
    }
    chunks.push(value);
  }
  const bytes = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) {
    bytes.set(chunk, offset);
    offset += chunk.byteLength;
  }
  return new TextDecoder().decode(bytes);
}

function allowRequest(userId: string, now: number): boolean {
  for (const [id, bucket] of buckets) if (bucket.resetAt <= now) buckets.delete(id);
  let bucket = buckets.get(userId);
  if (!bucket) {
    if (buckets.size >= 5000) return false;
    bucket = { count: 0, resetAt: now + 60_000 };
    buckets.set(userId, bucket);
  }
  if (bucket.resetAt <= now) {
    bucket.count = 0;
    bucket.resetAt = now + 60_000;
  }
  if (bucket.count >= requestsPerMinute) return false;
  bucket.count += 1;
  return true;
}
