import { invoke } from "@tauri-apps/api/core";
import { Route, Routes } from "react-router-dom";
import { About } from "./pages/About";
import { Settings } from "./pages/Settings";
import { Compose } from "./Compose";
import { LabelList } from "./LabelList";

export function App() {
  const archive = (id: number) => invoke("archive_thread", { id });
  const markRead = () => invoke("mark_read_batch");
  const sync = () => invoke("sync_now", { account: "default" });
  return (
    <main>
      <button onClick={() => archive(1)}>Archive</button>
      <button onClick={markRead}>Mark all read</button>
      <button onClick={sync}>Sync</button>
      <button disabled title="Export is disabled in this release">Export</button>
      <Compose body="" raw="" />
      <LabelList />
      <Routes>
        <Route path="/about" element={<About />} />
        <Route path="/settings" element={<Settings />} />
      </Routes>
    </main>
  );
}
