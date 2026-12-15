import {useState,useEffect,useRef} from "react";
import {errorText,imageLabel} from "./api";
export default function SwitchHarnessDialog({images,current,onCancel,onChanged}:{
  images:string[];current:string;onCancel:()=>void;onChanged:(image:string)=>Promise<void>
}){
  const [switching, setSwitching] = useState<string | null>(null);
  const busy = switching !== null;
  const [error, setError] = useState("");
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const element = dialog.current;
    const returnFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    element?.showModal();
    return () => {  if (element?.open) element.close(); returnFocus?.focus(); };
  }, []);
  const ready=images.filter(image=>image!==current);
  async function change(image: string) {
    if (!ready.includes(image) || busy) return;
    setSwitching(image);
    setError("");
    try {
      await onChanged(image);
    } catch (e) {
      setError(errorText(e, "Could not switch harness"));
      setSwitching(null);
    }
  }
  return (
    <dialog ref={dialog} className="switch-harness-dialog" aria-labelledby="switch-harness-title"
      onCancel={(event) => { event.preventDefault(); if (!busy) onCancel(); }}>
      <h2 id="switch-harness-title">Switch harness</h2>
      <p>Switching harness starts a new session.</p>
      {!ready.length && <p>No other harnesses are available.</p>}
      {ready.length > 0 && <fieldset disabled={busy}>
        <legend>Available harnesses</legend>
        {ready.map((image) => (
          <button key={image} type="button" className="switch-harness-choice" onClick={() => void change(image)}>
            {switching === image ? `Switching to ${imageLabel(image)}…` : imageLabel(image)}
          </button>
        ))}
      </fieldset>}
      {error && <div className="error" role="alert">{error}</div>}
      <div className="switch-harness-buttons">
        <button type="button" disabled={busy} onClick={onCancel} autoFocus>Cancel</button>
      </div>
    </dialog>
  );
}
