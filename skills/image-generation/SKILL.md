---
name: image-generation
description: "Use when the user wants an image made or changed: \"make an image for this post\", \"generate a product shot\", \"illustrate this article\", \"edit this photo\", \"remove the background\", \"give me a header image\". Freezes a brief, writes the prompt, generates through the host's image tool, checks the result against the brief and delivers the image with the prompt used. Never publishes or uploads. Not for UI or layout design, brand identity work, or video."
kind: capability
capabilityClass: workflow
discoverability: public
domain: null
operations:
  - produce
  - analyze
effects:
  - source-read
  - artifact-write
hostRequirements:
  - banana-image
---

# Image generation

Makes or edits a still image from a frozen brief and returns it with the prompt that made it. The
host's image tool does the generating: `banana-image` on Claude Code, Grok image generation on a
Grok bot. This skill writes the brief and the prompt, runs the tool, checks the result and delivers.

## Approval lines

- Never publish, post, upload, email or send an image anywhere. Save it where the user names and
  stop; the user publishes it.
- Never depict a real person, or use a logo, character or trademark, unless the user says they hold
  the rights or the permission. If they do not say, ask once, or use an invented subject instead.
- Never imitate a living artist's signature style by name. Describe the qualities wanted (line,
  palette, medium, mood) instead.
- Edit a copy. Never overwrite the user's original file.
- Credentials stay in the host. Never ask for or write out an API key.

## Method

1. **Freeze the brief.** Subject, use (post, article, ad, product page), size and aspect ratio,
   style, text that must appear in the image (exact wording), brand (palette, fonts, a named brand
   card if one applies) and rights. Ask only for what is missing and cannot be inferred. For an
   edit, name the source file and what must stay unchanged.
2. **Write the prompt.** One scene, in plain words: subject, setting, composition and camera or
   viewpoint, lighting, palette, medium, and the exact text in quotes. State what to avoid. Prefer
   concrete detail over adjectives. For an article, pick the few ideas worth a picture and write a
   shot list first (placement, core idea, what the picture shows); one image carries one idea.
3. **Generate** through the host's image tool, using the requested aspect ratio. For anything
   non-trivial make two or three variants that differ on composition or palette, not one candidate.
4. **Check at real size** against the brief: text spelled exactly as given, hands and faces
   plausible, no garbled or invented logos, no stray watermark, the right aspect ratio, the
   subject and rights as agreed. On a miss, fix the prompt once or twice and regenerate. If it is
   still wrong, say what is wrong rather than passing it.
5. **Deliver** the image path or handle, the exact prompt used, the size and aspect, and a one-line
   result against each brief point. Keep intermediate attempts out of the delivery folder.

## Without an image tool

If the host exposes no image tool, deliver the frozen brief and the final prompt as text and say
plainly that no image was generated. This skill ships no fallback generator. Never describe an
image as made when it was not.

## Not this skill

- UI, page layout, flyers, banners and ad layouts built from type and grid: `designer` (its static
  creative route), which may call this skill for the picture inside.
- Brand identity, logos and brand systems: `brand-identity`.
- Upscaling or restoring a file with a non-generative tool, video, animation, avatars and
  transcription: outside this skill; say so.
- Words in the post itself: `writing`.
