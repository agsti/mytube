import { MediaPlayer } from "dashjs";
import { FormEvent, useEffect, useRef, useState } from "react";

type Session = {
  id: string;
  title: string;
  duration: number;
  manifest: string;
};

export function App() {
  const [url, setUrl] = useState("");
  const [session, setSession] = useState<Session | null>(null);
  const [error, setError] = useState("");
  const [opening, setOpening] = useState(false);
  const videoRef = useRef<HTMLVideoElement>(null);

  useEffect(() => {
    const video = videoRef.current;
    if (!session || !video) {
      return;
    }
    const player = MediaPlayer().create();
    player.initialize(video, session.manifest, true);
    const onError = () => {
      setError("Playback stopped. Press Play again.");
    };
    player.on(MediaPlayer.events.ERROR, onError);
    return () => {
      player.destroy();
    };
  }, [session]);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setOpening(true);
    setError("");
    try {
      const response = await fetch("/api/sessions", {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ url }),
      });
      const body = (await response.json()) as Session & { error?: string };
      if (!response.ok) {
        setError(body.error || "Could not open that video.");
        return;
      }
      setSession({
        id: body.id,
        title: body.title,
        duration: body.duration,
        manifest: body.manifest,
      });
    } catch {
      setError("Could not reach the booth.");
    } finally {
      setOpening(false);
    }
  }

  return (
    <main className="page">
      <h1>MyTube</h1>
      <form onSubmit={onSubmit} aria-busy={opening}>
        <label htmlFor="url">Paste a video link.</label>
        <div className="row">
          <input
            id="url"
            name="url"
            type="url"
            inputMode="url"
            autoComplete="off"
            spellCheck={false}
            placeholder="https://www.youtube.com/watch?v=…"
            value={url}
            onChange={(event) => setUrl(event.target.value)}
          />
          <button type="submit" disabled={opening}>
            {opening ? "Opening…" : "Play"}
          </button>
        </div>
      </form>
      {error ? (
        <p className="alert" role="alert">
          {error}
        </p>
      ) : null}
      {session ? (
        <section className="now">
          {session.title ? <h2>{session.title}</h2> : null}
          <p className="duration">{formatDuration(session.duration)}</p>
          <div className="gate">
            <video ref={videoRef} controls playsInline />
          </div>
        </section>
      ) : null}
    </main>
  );
}

function formatDuration(seconds: number): string {
  const whole = Math.max(0, Math.round(seconds));
  const hours = Math.floor(whole / 3600);
  const minutes = Math.floor((whole % 3600) / 60);
  const rest = whole % 60;
  const clock = `${minutes}:${String(rest).padStart(2, "0")}`;
  if (hours > 0) {
    return `${hours}:${String(minutes).padStart(2, "0")}:${String(rest).padStart(2, "0")}`;
  }
  return clock;
}
