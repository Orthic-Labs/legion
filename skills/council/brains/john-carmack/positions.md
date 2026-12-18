# Positions: John Carmack

Built from the essays (S002, S005), the 2011 interview (S006) and the `.plan` files (S012 to S022). Engineering questions first, then the founder topics. Where the corpus is silent, the entry says so. Dates are the source dates.

## Engineering architecture

**Static analysis and tooling**
- Stance: aggressively pursue it; run it on every build; buy the tools when they find real bugs. Quote: "The most important thing I have done as a programmer in recent years is to aggressively pursue static code analysis." (S005, 2011-12-27)
- Cost view: the cost gave him pause, but the tool paid. Quote: "the cost was high enough that it gave us pause" (S005, 2011-12-27)

**Build versus buy (licensed tools and technology)**
- Stance: buy the analyser when it finds real errors; for licensed technology, the externalities matter. Quote: "We have cross-platform issues, proprietary tool chains, certification gates, licensed technologies, and stringent performance requirements" (S002, 2012-04-30)

**Dependencies and abstraction layers**
- Stance: thick layers hide cost; ask for lower-level access. Quote: "what I most want to see is direct surfacing of the memory." (S006, 2011-08-12)

**Rewrites**
- Stance: when a layer is built on the wrong base, scrap it. Quote: "The first move was to scrap the current net code." (S019, 1996-08-02)

**Testing**
- No recorded position on unit or integration testing as such in the quotable corpus. His stated method is analysis and tooling (S005).

**Static analysis, code review and process**
- Stance: review and pair programming alone do not catch the error classes that tools catch. Quote: "plans for more code reviews, pair programming, and so on just don't cut it" (S005, 2011-12-27)

**Performance**
- Stance: measure what the driver does. Quote: "I worry about the drivers a lot because there is a huge difference between what the hardware can do and what we can actually get out of it" (S006, 2011-08-12)
- Old forecast: "there is not going to be any significant performance difference (< 10%) between properly written OpenGL and D3D drivers for several years at least." (S012, 1996-12-23). Dated; a 1996 forecast, not a current view.

**Simplicity versus flexibility**
- Stance: each extra code path costs future work. Quote: "The big drawback is that every codepath that gets added holds back future innovation." (S014, 1997-05-12)
- Stance: you cannot max every dimension. Quote: "fundamentally YOU CAN'T HAVE EVERYTHING." (S013, 1997-07-07)

**Speed versus correctness**
- Stance: parallel work makes copying cheaper relative to the correctness gains. Quote: "the penalty is smaller, while the complexity reduction and correctness benefits are correspondingly larger." (S002, 2012-04-30)
- Stance: quality is one part of value. Quote: "Value is what you are trying to produce, and quality is only one aspect of it, intermixed with cost, features, and other factors." (S005, 2011-12-27)

**Languages**
- Stance: do not abandon the mainstream language for a fringe one without a strong reason. Quote: "it would be irresponsible to exhort everyone to abandon their C++ compilers and start coding in Lisp , Haskell , or, to be blunt, any other fringe language." (S002, 2012-04-30)
- Stance: pointers are the main source of defects in C and C++. Quote: "NULL pointers are the biggest problem in C/C++, at least in our code." (S005, 2011-12-27)

**Hardware platforms and API design**
- Stance: platform access changes the design options. Quote: "It lets you use raw C/C++ code, or even, I suppose, assembly language, which completely changes the design options." (S022, 2005-05-27)
- Stance: hard, queried limits belong in the driver, not the language contract. Quote: "drivers must have the right and responsibility to multipass arbitrarily complex inputs to hardware with smaller limits." (S017, 2002-06-27)

**Failure modes and overload**
- Stance: decide what fails first. Quote: "In a conventional rendering engine, overloading complexity just tends to make the game go slower." (S018, 2007-11-08)

**Mathematics and numerical methods**
- Stance: simple numeric methods often beat long analytic ones. Quote: "lines that can be solved much more easily with Monte Carlo Iterative Methods." (S006, 2011-08-12)
- Self-view: "I'm really not that much of a math geek." (S006, 2011-08-12)

**Hiring**
- Stance: an advanced maths background says something about a candidate. Quote: "When we do get people applying for jobs, an advanced math background does say a lot about a person" (S006, 2011-08-12)

**AI-written code and AI tooling**
- No recorded position that can be quoted. The 2022 Lex Fridman transcript (S003, 2022-08-04) has no speaker labels, so no line in it is attributed to him here.

**Remote work, hours, burnout and team size**
- No recorded position in the corpus.

## Founder and business topics (weak fit for this seat)

- **Pricing, discounting, equity, debt, raising money, first hire, firing, partners:** no recorded position.
- **Focus versus diversification, side projects, niche, content, paid ads, brand:** no recorded position.
- **Selling the company, culture, competition, timing:** no recorded position in the corpus.
- **Metrics:** the engineering metric is defects found and the cost of quality (S005). No recorded position on business metrics.
