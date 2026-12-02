/* Experimental local diagrams.net authoring. No remote editor fallback. */
(() => {
  'use strict';
  const empty = '<mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/></root></mxGraphModel>';
  const maxBytes = 200000;
  const size = text => new TextEncoder().encode(text).length;
  const language = 'drawio';

  function fences(editor) {
    const result = [];
    let open = null;
    for (let line = 0; line < editor.lineCount(); line++) {
      const text = editor.getLine(line);
      if (!open) {
        const match = /^ {0,3}(`{3,}|~{3,})(.*)$/.exec(text);
        if (match) open = {line, marker:match[1], language:match[2].trim().split(/\s+/,1)[0].toLowerCase(), closeLine:null};
      } else {
        const match = /^ {0,3}(`+|~+)\s*$/.exec(text);
        if (match && match[1][0] === open.marker[0] && match[1].length >= open.marker.length) {
          result.push({...open,closeLine:line});
          open = null;
        }
      }
    }
    if (open) result.push(open);
    return result;
  }
  function atCursor(editor) {
    const line = editor.getCursor().line;
    return fences(editor).find(f => line >= f.line && (f.closeLine === null || line <= f.closeLine));
  }
  function validXML(xml) {
    if (typeof xml !== 'string' || !xml.trim() || size(xml) > maxBytes || /<!DOCTYPE|<!ENTITY/i.test(xml)) throw Error('Invalid or oversized Draw.io XML.');
    const doc = new DOMParser().parseFromString(xml,'application/xml');
    if (doc.querySelector('parsererror') || !['mxfile','mxGraphModel'].includes(doc.documentElement.localName)) throw Error('Invalid Draw.io XML. The Markdown source was not changed.');
    return xml;
  }
  function attach(editor) {
    const toolbar = document.querySelector('.editor-toolbar');
    if (!toolbar) return [];
    const button = document.createElement('button');
    button.type = 'button';
    button.id = 'drawio-open';
    button.textContent = 'Diagram';
    button.hidden = true;
    toolbar.append(button);
    const dialog = document.createElement('dialog');
    dialog.id = 'drawio-dialog';
    dialog.setAttribute('aria-labelledby','drawio-title');
    dialog.innerHTML = '<div class="drawio-shell"><header><h2 id="drawio-title">Draw.io diagram</h2><button id="drawio-cancel" type="button">Cancel</button></header><div id="drawio-frame-host"></div><p id="drawio-status" role="status">Loading the local editor…</p></div>';
    document.body.append(dialog);
    const host = dialog.querySelector('#drawio-frame-host');
    const status = dialog.querySelector('#drawio-status');
    const records = new Map();
    let active = null, ready = false, revision = 0, queued = false;
    let cachedFences = [];

    function report(message) { status.textContent = message; }
    function canEdit() { return ready && !editor.getOption('readOnly'); }
    function cursorFence() {
      const line = editor.getCursor().line;
      return cachedFences.find(f => line >= f.line && (f.closeLine === null || line <= f.closeLine));
    }
    function close() { if (dialog.open) dialog.close('cancel'); }
    function open(mode, fence) {
      if (!canEdit() || active) return;
      try {
        if (fence?.closeLine === null) throw Error('Close the surrounding Markdown fence before editing a diagram.');
        let source = empty, from, to;
        if (mode === 'edit') {
          from = {line:fence.line+1,ch:0};
          to = {line:fence.closeLine,ch:0};
          source = validXML(editor.getRange(from,to).trim());
        } else {
          const line = fence ? fence.closeLine : editor.getCursor().line;
          from = to = {line,ch:editor.getLine(line).length};
        }
        const frame = document.createElement('iframe');
        frame.title = 'Local Draw.io diagram editor';
        frame.setAttribute('sandbox','allow-scripts');
        frame.referrerPolicy = 'no-referrer';
        // The frame receives no credentials, API callbacks or workspace paths.
        const url = new URL('/editor/drawio-local/index.html',location.origin);
        for (const [key,value] of Object.entries({embed:'1',proto:'json',spin:'1',offline:'1',local:'1',libraries:'0',ui:document.documentElement.dataset.theme === 'light' ? 'min' : 'dark'})) url.searchParams.set(key,value);
        const session = {mode,from,to,source,frame,revision,document:editor.getDoc(),opener:document.activeElement,initialized:false};
        active = session;
        host.replaceChildren(frame);
        report('Loading the local editor…');
        dialog.showModal();
        frame.src = url.href;
        session.timer = setTimeout(() => { if (active === session && !session.initialized) report('The isolated Draw.io editor could not start. Cancel to keep your source unchanged.'); }, 20000);
      } catch (error) {
        report(error.message);
        if (!dialog.open) dialog.showModal();
      }
    }
    function insert() { open('new',atCursor(editor)); }
    function edit() {
      const fence = atCursor(editor);
      if (fence?.language === language) open('edit',fence);
    }
    function apply(session, xml) {
      if (session !== active || !dialog.open || !session.initialized) return;
      try {
        validXML(xml);
        if (!canEdit() || editor.getDoc() !== session.document || revision !== session.revision) throw Error('The Markdown changed while the diagram was open. Cancel and reopen the diagram.');
        // XML must not create a closing Markdown fence or a second block.
        if (/^ {0,3}(?:`{3,}|~{3,})\s*$/m.test(xml)) throw Error('XML contains an unsafe Markdown fence marker.');
        const value = editor.getValue();
        const start = editor.indexFromPos(session.from);
        const end = editor.indexFromPos(session.to);
        const body = session.mode === 'edit' ? xml.trim()+'\n' :
          (start ? '\n\n' : '')+'```drawio\n'+xml.trim()+'\n```'+(end < value.length ? '\n\n' : '');
        if (size(value.slice(0,start)+body+value.slice(end)) > maxBytes) throw Error('The Markdown would exceed 200,000 bytes.');
        editor.operation(() => {
          editor.changeGeneration(true);
          editor.replaceRange(body,session.from,session.to,'+drawio');
          editor.changeGeneration(true);
        });
        dialog.close('apply');
      } catch (error) { report(error.message); }
    }
    window.addEventListener('message',event => {
      const session = active;
      if (!session || event.source !== session.frame.contentWindow || event.origin !== 'null' || typeof event.data !== 'string' || size(event.data) > maxBytes*2) return;
      let message;
      try { message = JSON.parse(event.data); } catch { return; }
      if (!message || typeof message !== 'object' || Array.isArray(message)) return;
      if (message.event === 'init' && !session.initialized) {
        session.initialized = true;
        clearTimeout(session.timer);
        session.frame.contentWindow.postMessage(JSON.stringify({action:'load',xml:session.source,autosave:0}), '*');
        report('Use Save in Draw.io to apply the XML. Cancel keeps the original Markdown.');
      } else if (message.event === 'save' && typeof message.xml === 'string') {
        apply(session,message.xml);
      } else if (message.event === 'exit') {
        close();
      }
    });
    dialog.querySelector('#drawio-cancel').addEventListener('click',close);
    dialog.addEventListener('close',() => {
      const session = active;
      const applied = dialog.returnValue === 'apply';
      clearTimeout(session?.timer);
      active = null;
      host.replaceChildren();
      if (applied) { editor.refresh();editor.focus(); }
      else if (session?.opener?.isConnected) session.opener.focus();
      else button.focus();
    });
    button.addEventListener('click',() => atCursor(editor)?.language === language ? edit() : insert());

    function refresh() {
      queued = false;
      cachedFences = fences(editor);
      const previous = new Map();
      for (const record of records.values()) {
        const at = record.anchor.find();
        if (at) previous.set(at.line,record.collapsed);
        record.fold?.clear();
        record.widget?.clear();
        record.anchor.clear();
      }
      records.clear();
      button.disabled = !canEdit();
      button.textContent = atCursor(editor)?.language === language ? 'Edit diagram' : 'Diagram';
      if (!ready) return;
      for (const fence of cachedFences) {
        if (fence.language !== language || fence.closeLine === null) continue;
        const body = editor.getRange({line:fence.line+1,ch:0},{line:fence.closeLine,ch:0});
        try { validXML(body); } catch { continue; } // Invalid XML stays visible and recoverable.
        const record = {anchor:editor.setBookmark({line:fence.line,ch:0},{insertLeft:true}),collapsed:previous.get(fence.line) ?? true};
        const root = document.createElement('span');
        root.className = 'excalidraw-fence-controls excalidraw-fence-controls--folded drawio-fence-controls';
        root.setAttribute('cm-ignore-events','true');
        const label = document.createElement('span');
        label.className = 'excalidraw-fence-controls__label';
        label.textContent = 'Draw.io diagram';
        const toggle = document.createElement('button');
        toggle.type = 'button';
        toggle.className = 'excalidraw-fence-controls__button';
        toggle.textContent = record.collapsed ? 'Show XML' : 'Hide XML';
        toggle.setAttribute('aria-expanded',String(!record.collapsed));
        toggle.addEventListener('click',() => {
          record.collapsed = !record.collapsed; refresh();
          requestAnimationFrame(() => records.get(fence.line)?.toggle?.focus());
        });
        record.toggle = toggle;
        toggle.addEventListener('keydown',event => {
          if (event.key !== ' ' && event.code !== 'Space') return;
          event.preventDefault();
          if (!event.repeat) toggle.click();
        });
        const action = document.createElement('button');
        action.type = 'button';
        action.className = 'excalidraw-fence-controls__button';
        action.textContent = 'Edit diagram';
        action.disabled = !canEdit();
        action.addEventListener('click',() => open('edit',fence));
        for (const type of ['mousedown','click','keydown']) root.addEventListener(type,event => event.stopPropagation());
        root.append(label,toggle,action);
        if (record.collapsed && fence.closeLine > fence.line+1) {
          const line = fence.closeLine-1;
          record.fold = editor.markText({line:fence.line+1,ch:0},{line,ch:editor.getLine(line).length},{collapsed:true,clearOnEnter:false,replacedWith:root});
        } else {
          record.widget = editor.addLineWidget(fence.line,root,{noHScroll:true});
        }
        records.set(fence.line,record);
      }
    }
    function schedule() { if (!queued) { queued = true;requestAnimationFrame(refresh); } }
    editor.on('change',() => { revision++;schedule(); });
    editor.on('swapDoc',() => { revision++;schedule(); });
    editor.on('cursorActivity',() => { button.textContent = cursorFence()?.language === language ? 'Edit diagram' : 'Diagram'; });
    editor.on('optionChange',(_editor,option) => { if (option === 'readOnly') schedule(); });
    fetch('/editor/drawio-local/markata-ready.json',{cache:'no-store'}).then(response => {
      if (!response.ok) throw Error('Local Draw.io editor unavailable');
      return response.json();
    }).then(manifest => {
      if (manifest.version !== '32.6.10' || manifest.experimental !== true) return;
      ready = true;button.hidden = false;refresh();
    }).catch(() => {});
    return [
      {id:'insert-drawio-diagram',label:'Insert Draw.io diagram',description:'Create a diagram using the local visual editor.',aliases:'drawio draw.io diagrams.net flowchart diagram',when:canEdit,run:insert},
      {id:'edit-drawio-diagram',label:'Edit Draw.io diagram',description:'Edit the diagram at the current cursor.',aliases:'drawio draw.io diagrams.net flowchart diagram',when:() => canEdit() && atCursor(editor)?.language === language,run:edit},
    ];
  }
  window.MarkataDrawio = {attach};
})();
