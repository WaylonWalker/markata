"""Behavior checks shared by the three real editor browser integrations."""
import re

from playwright.sync_api import expect


def select_keymap(page, keymap):
    selector = page.locator('#keymap')
    settings_were_closed = not selector.is_visible()
    if settings_were_closed:
        page.get_by_role('button', name='Editor settings').click()
    selector.select_option(keymap)
    if settings_were_closed:
        page.get_by_role('button', name='Close settings').click()


def check_commands(page, preview):
    dialog = page.get_by_role('dialog', name='Command Palette')
    query = page.get_by_role('combobox', name='Find a command or action')
    value = lambda: page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")

    def select_text(text, start=0, end=None):
        page.evaluate("""({text,start,end}) => {
          const cm = document.querySelector('.CodeMirror').CodeMirror;
          cm.setValue(text); cm.clearHistory();
          cm.setSelection(cm.posFromIndex(start),cm.posFromIndex(end ?? text.length));
          cm.focus();
        }""", {'text': text, 'start': start, 'end': end})

    # Each keymap must permit opening the palette. Cancellation preserves selection.
    for keymap in ['default', 'vim', 'emacs', 'sublime']:
        select_keymap(page, keymap)
        select_text('Keep this text', 5, 9)
        page.keyboard.press('Control+Shift+P')
        expect(dialog).to_be_visible()
        expect(query).to_be_focused()
        query.fill('not-a-real-command')
        expect(dialog.get_by_role('status')).to_contain_text('No matching commands')
        page.keyboard.press('Enter')
        expect(dialog).to_be_visible()
        page.keyboard.press('Escape')
        expect(dialog).not_to_be_visible()
        assert value() == 'Keep this text'
        assert page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getSelection()") == 'this'
        assert page.evaluate("document.querySelector('.CodeMirror').CodeMirror.hasFocus()")

    select_keymap(page, 'default')
    page.keyboard.press('Control+Shift+P')
    expect(dialog).to_be_visible()
    page.keyboard.press('Escape')
    expect(dialog).not_to_be_visible()
    if not page.evaluate('Boolean(window.MarkataShortcuts)'):
        # Standalone Python and WASM workbenches still support Meta+K.
        page.keyboard.press('Meta+K')
        expect(dialog).to_be_visible()
        page.keyboard.press('Escape')
        expect(dialog).not_to_be_visible()
    select_text('Important')
    page.locator('#commands').click()
    query.fill('HIGHLIGHT text')
    expect(dialog.get_by_role('option').first).to_have_attribute('id', 'markdown-command-highlight')
    page.keyboard.press('Enter')
    assert value() == '==Important=='
    expect(preview.locator('mark')).to_have_text('Important')
    page.evaluate("document.querySelector('.CodeMirror').CodeMirror.undo()")
    assert value() == 'Important'
    page.evaluate("document.querySelector('.CodeMirror').CodeMirror.redo()")
    assert value() == '==Important=='

    # Indentation and blank-line boundaries retain both surrounding paragraphs.
    select_text('Before\nfirst\nsecond\nAfter', 7, 19)
    page.locator('#commands').click()
    query.fill('note box')
    page.keyboard.press('Enter')
    assert value() == 'Before\n\n!!! note "Note"\n    first\n    second\n\nAfter'
    expect(preview.locator('.admonition.note')).to_contain_text('second')
    page.evaluate("document.querySelector('.CodeMirror').CodeMirror.undo()")
    assert value() == 'Before\nfirst\nsecond\nAfter'

    # Three contextual prompt suggestions can be rerolled, inserted as a
    # hidden-marker Markdown block, and omitted from the next suggestion set.
    select_text('Before\nAfter', 7, 7)
    page.locator('#commands').click()
    query.fill('writer block')
    prompt_rows = dialog.locator('[role=option][id^="markdown-command-writing-prompt-"]:not(#markdown-command-writing-prompt-more)')
    expect(prompt_rows).to_have_count(3)
    first_set = prompt_rows.evaluate_all('(rows) => rows.map(row => row.id)')
    dialog.locator('#markdown-command-writing-prompt-more').click()
    expect(dialog).to_be_visible()
    expect(query).to_have_value('prompt')
    rerolled_set = prompt_rows.evaluate_all('(rows) => rows.map(row => row.id)')
    assert set(first_set) != set(rerolled_set)
    prompt_rows.first.click()
    source = value()
    assert source.startswith('Before\n\n> **Writing prompt**\n>\n> ')
    assert source.endswith('<!-- #prompt -->\n\nAfter')
    prompt_text = source.split('\n> ', 2)[2].split(' <!-- #prompt -->', 1)[0]
    assert page.evaluate("""text => window.MarkataWritingPrompts.extractPromptOccurrences(text).map(item => item.text)""", source) == [prompt_text]
    prompt_preview = preview.locator('blockquote').filter(has_text='Writing prompt')
    expect(prompt_preview).to_contain_text(prompt_text)
    expect(prompt_preview).not_to_contain_text('#prompt')
    cursor_index = page.evaluate("""() => {
      const editor = document.querySelector('.CodeMirror').CodeMirror;
      return editor.indexFromPos(editor.getCursor());
    }""")
    assert cursor_index == source.index('After')
    page.locator('#commands').click()
    query.fill('writing prompt')
    expect(dialog.get_by_role('option').filter(has_text=prompt_text)).to_have_count(0)
    page.keyboard.press('Escape')
    page.evaluate("document.querySelector('.CodeMirror').CodeMirror.undo()")
    assert value() == 'Before\nAfter'

    # Keyboard navigation updates the accessible active descendant.
    select_text('')
    page.locator('#commands').click()
    first = query.get_attribute('aria-activedescendant')
    page.keyboard.press('ArrowDown')
    assert query.get_attribute('aria-activedescendant') != first
    page.keyboard.press('ArrowUp')
    assert query.get_attribute('aria-activedescendant') == first
    page.keyboard.press('ArrowUp')
    expect(dialog.get_by_role('option').last).to_have_attribute('aria-selected', 'true')
    # Native modal tab traversal stays in the dialog.
    page.keyboard.press('Tab')
    assert page.evaluate("document.activeElement.closest('dialog') !== null")
    dialog.get_by_role('button', name='Close commands').click()
    assert value() == ''

    # Custom element families insert runnable standalone syntax in every runtime.
    for search, command_id, selector in [
        ('road steps', 'road-steps', '.road.steps[data-road-ready]'),
        ('Article card', 'md-card', '.md-card'),
        ('Icon feature row', 'md-feature', '.md-feature .icon svg'),
        ('Measurement meter', 'md-meter', 'meter[value="45"]'),
        ('Markdown source disclosure', 'md-source', 'details.md-source'),
        ('Interactive checklist', 'md-checklist', '.md-checklist input:not([disabled])'),
        ('Lucide: zodiac-aries', 'lucide-zodiac-aries', '[data-icon="lucide/zodiac-aries"] svg'),
        ('Mermaid: sequence', 'mermaid-sequence', 'pre.mermaid svg'),
    ]:
        select_text('Replace this with an icon' if command_id.startswith('lucide-') else '')
        page.locator('#commands').click()
        query.fill(search)
        dialog.locator('#markdown-command-' + command_id).click()
        expect(preview.locator(selector).first).to_be_visible(timeout=30000)

    # Icon names beyond the initial result window remain searchable, while the
    # unfiltered modal stays bounded. Site requirements are visible before insert.
    select_text('')
    page.locator('#commands').click()
    expect(dialog.get_by_role('status')).to_contain_text('Showing 60 of')
    expect(dialog.get_by_role('option')).to_have_count(60)
    query.fill('Web Awesome:')
    expect(dialog.locator('[role=option][id^=markdown-command-wa-]')).to_have_count(11)
    expect(dialog.locator('#markdown-command-wa-details')).to_contain_text('Requires the webawesome plugin and runtime')
    dialog.locator('#markdown-command-wa-details').click()
    assert value().startswith('::: wa-details {summary="Read more"}')
    page.evaluate("document.querySelector('.CodeMirror').CodeMirror.undo()")
    assert value() == ''

    # Click execution, default placeholder and actual chart rendering.
    page.locator('#commands').click()
    query.fill('chartjs')
    dialog.locator('#markdown-command-chart').click()
    assert value().startswith('```chartjs\n')
    expect(preview.locator('canvas')).to_be_visible(timeout=30000)
    # Browser-only editors keep a device draft; the Go editor saves site files.
    expect(page.locator('#saved')).to_contain_text(re.compile(r'Draft saved|Saved to site'))
    page.reload()
    expect(preview.locator('canvas')).to_be_visible(timeout=60000)
    assert value().startswith('```chartjs\n')

    # Small-screen access and backdrop cancellation.
    page.set_viewport_size({'width': 390, 'height': 844})
    page.locator('#commands').click()
    expect(dialog).to_be_visible()
    box = dialog.bounding_box()
    assert box['x'] >= 0 and box['x'] + box['width'] <= 390
    page.mouse.click(2, 2)
    expect(dialog).not_to_be_visible()
    page.set_viewport_size({'width':1280, 'height':720})
    # Restore the expected initial fixture for the existing parity checks.
    select_text('# A place to think')
    expect(preview.locator('h1')).to_have_text('A place to think')
