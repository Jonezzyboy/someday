import {ChooseDataDir, GetSettings, SaveSettings} from '@wailsjs/go/main/App';
import {main} from '@wailsjs/go/models';
import {toast} from './toast';

const dialog = document.getElementById('settings') as HTMLDialogElement;
const form = dialog.querySelector('form')!;
const field = (name: string) => form.elements.namedItem(name) as HTMLInputElement;
const dataDir = document.getElementById('data-dir')!;
// The path box truncates from the left via direction: rtl; the LRM keeps the leading "/" in place.
const showPath = (p: string) => { dataDir.textContent = `\u200E${p}`; dataDir.title = p; };

let onDataChanged = () => {};

export async function openSettings(dataChanged: () => void) {
  onDataChanged = dataChanged;
  const s = await GetSettings();
  showPath(s.dataDir);
  for (const k of ['jiraSite', 'jiraEmail', 'jiraProject', 'jiraIssueType'] as const) field(k).value = s[k];
  field('jiraToken').value = '';
  field('jiraToken').placeholder = s.hasJiraToken ? 'Saved in Keychain' : 'Paste an API token';
  dialog.showModal();
}

document.getElementById('choose-dir')!.onclick = async () => {
  try {
    const msg = await ChooseDataDir();
    if (!msg) return;
    showPath((await GetSettings()).dataDir);
    toast(msg);
    onDataChanged();
  } catch (e) {
    toast(String(e), 'error');
  }
};

form.onsubmit = async e => {
  if ((e.submitter as HTMLButtonElement | null)?.value !== 'save') return;
  e.preventDefault();
  const input = Object.fromEntries(['jiraSite', 'jiraEmail', 'jiraProject', 'jiraIssueType', 'jiraToken']
    .map(k => [k, field(k).value]));
  try {
    await SaveSettings(main.SettingsInput.createFrom(input));
    dialog.close();
    toast('Settings saved');
  } catch (err) {
    toast(String(err), 'error');
  }
};
