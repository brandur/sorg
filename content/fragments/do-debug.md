+++
hook = "Skipping the debugger is fine as a personal choice, but it's poor advice to spread to others. John Carmack is right that it gives you insight you won't get from reading code, and nothing else compares for the hardest bugs."
published_at = 2016-06-23T03:31:58Z
title = "_Do_ debug"
+++

From a random person on [Twitter this morning][dont-debug]:

> I do not use a debugger <a href="http://lemire.me/blog/2016/06/21/i-do-not-use-a-debugger/" rel="nofollow">http://lemire.me/blog/2016/06/21/i-do-not-use-a-debugger/</a>
>
> -- @Code\_Analysis

And [John Carmack's response][do-debug]:

> I take the contrary position -- aggressive use of a debugger gives you
> insight you won't get by mere inspection.
>
> -- @ID\_AA\_Carmack

Only one of these people is right.

If you haven't taken the time to learn how to properly use a tool so that it
becomes an effective part of workflow, that's fine. It's a personal choice. But
it's intellectual bankruptcy to try and spread this dubious practice by
implying that it has any sort of legitimacy.

It's not desirable or practical to break out a debugger at every turn, but it's
still a tool that should be kept within arm's reach. When it comes to stepping
through and introspecting how an unfamiliar program executes at runtime, or
squashing some of those hardest bugs, there's quite simply nothing else
comparable.

[do-debug]: https://twitter.com/ID_AA_Carmack/status/745638167068319744
[dont-debug]: https://twitter.com/Code_Analysis/status/745542120379809792
