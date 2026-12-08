import type { components } from "@/lib/api/v1";

type LoginResponse = components["schemas"]["schema.LoginResponse"];
const key = "qatarina.auth.user";

// Uploaded files (documents, test result attachments) are opened through
// plain links and images, which can't send the Authorization header. The API
// also accepts the token from this cookie, so it is kept in step with the
// stored login.
const authCookie = "_qatarina_auth";

function setAuthCookie(token?: string) {
  const secure = window.location.protocol === "https:" ? "; Secure" : "";
  document.cookie = token
    ? `${authCookie}=${encodeURIComponent(token)}; Path=/; SameSite=Strict${secure}`
    : `${authCookie}=; Path=/; Max-Age=0; SameSite=Strict${secure}`;
}

export function getStoredUser(): LoginResponse | null {
  const raw = localStorage.getItem(key);
  if (!raw) return null;
  try {
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

export function setStoredUser(user: LoginResponse | null) {
  if (user) {
    localStorage.setItem(key, JSON.stringify(user));
  } else {
    localStorage.removeItem(key);
  }
  setAuthCookie(user?.token);
}

// People signed in before the cookie existed get it without signing in again
setAuthCookie(getStoredUser()?.token);
