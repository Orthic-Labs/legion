---
name: image-generation
description: "Use to make or edit a still image: post, product shot, illustration or background removal. Delivers it with its prompt; never publishes."
metadata:
  legion:
    domain: design
    tier: domain
    version: 1.0.1
    effects: [source-read, artifact-write]
    host_requirements: [banana-image]
    phone_capable: false
---

# Image generation

Makes or edits a still image from a frozen brief and returns it with the prompt that made it. The host's image tool does the generating: `banana-image` on Claude Code, Grok image generation on a Grok bot. This skill writes the brief and prompt, runs the tool, checks the result and delivers.

## Approval lines

- Never publish, post, upload, email or send an image anywhere. Save it where the user names and stop; the user publishes it.
- Never depict a real person, or use a logo, character or trademark, unless the user says they hold the rights or permission. If they do not say, ask once, or use an invented subject instead.
- Never imitate a living artist's signature style by name. Describe the qualities wanted (line, palette, medium, mood) instead.
- Edit a copy. Never overwrite the user's original file.
- Credentials stay in the host. Never ask for or write out an API key.

## Method

1. **Freeze the brief.** Subject, use (post, article, ad, product page), size and aspect ratio, style, exact text that must appear, brand (palette, fonts, a named brand card if one applies) and rights. Ask only for what is missing and cannot be inferred. For an edit, name the source file and what must stay unchanged.
2. **Write the prompt.** One scene in plain words: subject, setting, composition and viewpoint, lighting, palette, medium, and exact text in quotes. State what to avoid. Prefer concrete detail to adjectives. For an article, pick the few ideas worth a picture and write a shot list first (placement, core idea, what it shows); one image carries one idea.
3. **Generate** through the host's image tool at the requested aspect ratio. For anything non-trivial make two or three variants that differ in composition or palette.
4. **Check at real size** against the brief: text spelled exactly, hands and faces plausible, no garbled or invented logos, no stray watermark, the right aspect ratio, and the subject and rights as agreed. On a miss, fix the prompt once or twice and regenerate. If still wrong, say what is wrong rather than passing it.
5. **Deliver** the image path or handle, the exact prompt, size and aspect, and a one-line result against each brief point. Keep intermediate attempts out of the delivery folder.

## Without an image tool

If the host exposes no image tool, deliver the frozen brief and final prompt as text and say plainly that no image was generated. This skill ships no fallback generator. Never describe an image as made when it was not.

## Not this skill

- UI, page layout, flyers, banners and ad layouts built from type and grid: `designer` (its static creative route), which may call this skill for the picture inside.
- Brand identity, logos and brand systems: `brand-identity`.
- Upscaling or restoring with a non-generative tool, video, animation, avatars and transcription: outside this skill; say so.
- Words in the post itself: `writing`.
