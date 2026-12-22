import { invoke } from "@tauri-apps/api/core";

export function Compose({ body, raw }: { body: string; raw: string }) {
  const save = () => invoke("save_draft", { body });
  const close = () => invoke("close_compose", { body });
  const discard = () => invoke("discard_draft");
  const subject = () => invoke<string>("subject_of", { raw });
  const label = () => invoke<string>("label_of", { raw });
  const remind = () => invoke("set_reminder", { minutes: 5 });
  return (
    <div>
      <button onClick={save}>Save draft</button>
      <button onClick={close}>Close</button>
      <button onClick={discard}>Discard draft</button>
      <button onClick={subject}>Subject</button>
      <button onClick={label}>Label</button>
      <button onClick={remind}>Remind me</button>
    </div>
  );
}
