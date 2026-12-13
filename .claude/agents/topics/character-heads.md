# Character heads and faces

Read this before building any head that has a face: human, humanoid,
anthro or animal character.

Node type keys, ports, the one-march rule, the paint-field recipe,
pivots and `LookAtNode` are in `topics/organic-sdf-modeling.md`; sweeps
are in the orchestrator's node table.

`W` is the cranium's width. State every proportion against it. The
numbers here are starting values: measure what you built against them
and adjust by eye.

## What makes a face unsettling

- **Eyes that look in different directions.** An eye aimed along the
  surface normal where it sits points outward, because the two normals
  diverge.
- **An opening that is all iris with a small pupil.**
- **Mixed realism**: anatomically layered, glossy eyeballs in a soft
  simplified head, or any part more detailed than the rest.
- **No mouth.** A lower jaw smooth-unioned into the head erases the lip
  line.
- **A muzzle or nose that is a cone on a ball**, with no planes and no
  step between the eyes.
- **A brow built as geometry.** A slab above the eye bakes in a worried
  or angry expression that no pose can remove.
- **Lumps.** Short chains blended at a radius close to their own size
  turn into growths.

## Order of work

1. **Declare one style level in a sentence** and hold every part to it.
   If the head is simplified, the eyes, teeth, tongue and fur are
   simplified to the same degree.
2. **Write the proportions as ratios of `W`** before building: eye
   width, eye spacing, eye height, muzzle or nose length and width, ear
   height.
3. **Block out the grey silhouette first**: cranium, muzzle or jaw mass,
   ears, neck stub. Check front, side and three-quarter. No feature and
   no colour until the silhouette reads.
4. **Eyes next.**
5. **Mouth**, then secondary forms (tufts, lashes), then colour.
6. **Run the checks** below at every checkpoint, in writing.

## Eyes

**One gaze target.** Put a single point in front of the face, about
`6 W` ahead at eye height, and aim both irises at it. Nothing else may
rotate an iris. Measure the angle between the two aim directions: a few
degrees converging is right, any divergence is a failure. If the target
is a control, damp how far the irises follow it so a near target does
not cross the eyes.

**The eye is a sphere set into the head.** Radius about 0.65 of the
visible eye width, centred inside the skull so the face wraps around
it. A flat disc or shallow dome disappears in profile. It is a separate
mesh with its own material, not part of the skin's march.

**Define the opening from the front.** An almond centred on the
forward-aimed iris, with a soft point at the outer corner. Extend only
the outer corner around the sphere, about 0.16 rad, so the eye shows in
profile. In a pure side view the eye shows its iris edge plus a sliver
of white, 0.15 to 0.2 of the eye width. More than that is a goggle with
a slab of white.

**The lid is the head's own surface.** Blend the skin around a sphere
slightly larger than the eye, sharing its centre, and cut the opening
into that. Closing the eye rotates the opening's upper edge about the
eye centre. A separate lid shell reads as a stepped ring. If the lid
stands proud of the face, raise the face around the eye; do not shrink
the lid.

**At rest the upper lid covers 15 to 25% of the iris.** White above the
iris reads as shock; white all around reads as terror. Measure the
coverage.

**Pupil at least half the iris diameter.** Small pupils read as hostile.

**A highlight in both eyes, on the same side, fixed in the head's
frame.** It does not follow the gaze. No highlight reads as dead.

**The lash line is a thin tapered mesh** seated on the lid edge by
raycast, in its own dark material. Check it half-closed and closed: it
must not trail into a wing past the outer corner.

**Never fix a local eye problem by rotating the iris.** Yawing an iris
outward to centre it in a turned opening makes the eyes diverge.

## Muzzle or nose mass

- **Build it from planes**: the intersection of a top, two sides, a
  front and an underside, with the edges rounded at about `0.13 W` and
  the whole blended into the face at about `0.07 W`. A `check_outline`
  warning about planar primitives in an organic part is expected here.
- **A wedge in profile, not a beam.** The bridge descends about 15
  degrees from a step between the eyes, the tip is about half the
  height of the base, and the front rakes back under the nose.
- **The step between the eyes is the key angle of the profile.** Without
  it the forehead and bridge are one line.
- **Two soft lip masses under the nose** carry the mouth and stop the
  front from being a flat cap.
- **The nose is its own mesh and material**, seated by raycast.
- From the front the muzzle flows into the cheeks. A visible ring where
  it joins reads as stuck on.

## Mouth, closed

- **The mouth is a mesh, not paint and not a seam.** A thin tube swept
  along points raycast onto the surface, in a dark material. Radius
  about `0.009 W`, tapering to nothing over the last 12% at each corner.
  Half that is invisible at thumbnail size.
- **It follows the forms under it**: over two lip masses it is a shallow
  "w" with a short vertical line up to the nose.
- **Corner height is the expression control.** A small upturn at the
  corners is the difference between friendly and blank.
- It is visible from the front, three-quarter and side.

## Mouth, opening

- **One control, 0 to 1, where 0 is exactly the closed head.** After
  every change compare the closed state against the previous version by
  bounding box, triangle count and side-by-side renders.
- **The lower jaw is one rigid piece on one transform**: a small slide
  back, then a rotation about a horizontal axis. Apply that single
  transform to everything that rides with the jaw: its field, tongue,
  lower teeth, lower lip line.
- **Hinge well behind the mouth corner**, about `0.3 W` back and
  slightly above the lip line. Up to 28 degrees gives a front gap of
  0.25 to `0.3 W`. A hinge near the lips makes the jaw flap like a lid.
- **Slide the jaw back as it drops**, about `0.02 W` at full open. A
  long muzzle that only rotates reads as a crocodile.
- **The mouth corner opens too.** The gap at any point grows with its
  distance from the hinge. The cheek covers it; moving the hinge does
  not close it.
- **Keep the jaw inside the head's single march** for a seamless skin,
  joined with a blend whose radius is near zero when closed and grows
  with the opening. One export then holds one pose. A jaw that must be
  keyframed is its own model on its pivot, with a visible seam
  (`topics/animation.md`).
- **The jaw is its own shape, not "everything below the mouth line".**
  Cutting the head along the lip line gives a thin plate with a rim
  that copies the upper lip. The jaw carries the chin and the whole
  under-jaw volume, is at most 0.8 of the upper mass's width, and has
  one smooth rim that sits just inside the upper lip when closed.
  Nothing stays behind directly beneath it when it opens.
- **Lips have thickness.** The cavity starts behind a wall of at least
  `0.04 W` on each lip and never breaks through a lip's front or side.
- **Each lip gets its own dark line, lying on solid lip.** The lower one
  is 0.75 of the upper's thickness and sits under the skin when closed.
  Seat each line on the lip edge as cut, not on the closed surface, or
  it hangs in the air once the mouth opens.
- **The interior is a separate lining mesh, not paint.** A thin shell
  straddling the cavity wall, in its own dark warm material, clipped to
  just inside the outer skin so it stops short of the lip edge. Every
  surface seen through the open mouth other than tongue and teeth is
  lining, including walls beside the jaw that only appear as it opens.
- **Tongue and teeth are separate meshes at the same style level.** A
  tongue lighter than the cavity, about 0.6 of the trough width. Two
  rounded canines and a low ridge per jaw, upper canines about `0.05 W`
  long. Rows of individual sharp teeth read as a threat.
- **Upper teeth mostly covered** at a medium opening: canine tips only.
  Exposed upper gums or a full upper row reads as a snarl.
- **Place teeth and tongue from the mouth's own measurements**, so
  other profiles do not push them through a lip.
- **Everything is hidden when closed.** Sample the head field at the
  tooth tips and tongue tip and confirm they are inside.

## Fur, tufts and the crown

- **A tuft is a flattened tapered curve**, built with
  `create_tapered_curve_subgraph` and unioned into the head's field.
  Round chains read as fingers.
- **Few and large**: three per side in staggered lengths, base radii
  about 0.175, 0.15 and `0.125 W`, sharing one flow direction, with the
  largest setting the silhouette.
- **Check them from behind**, where tufts most easily read as separate
  spikes.
- **The crown is one continuous dome.** Forelocks built from short
  chains read as lumps.
- **Ears have thickness** and their own inner colour.

## Colour

- Vertex paint on a marched head is only as sharp as the march. Use it
  for large soft regions. Anything graphic (lines, lashes, the mouth
  interior, the nose, eye parts) is a separate mesh with its own
  material.
- Put paint boundaries on the form's plane changes, where softness is
  hidden.
- Paint on a part that does not move must not change when a pose
  control changes. A blend whose radius grows with a pose control can
  push the surface out past its paint region.

## Checks

Answer each in writing at every checkpoint, from renders, naming the
render. A check with a number gets the number. Look at the renders
again before answering 6, 7 and 15.

1. Do both eyes look at the same point, from the front and from both
   three-quarter views? Give the angle between the two iris aims.
2. Is any white visible above or below either iris at rest?
3. Is the pupil at least half the iris diameter?
4. Is there a highlight in both eyes, on the same side?
5. Is the mouth visible from the front, three-quarter and side?
6. In one word, what expression does this face have? If the word is not
   the intended one, that is a defect to fix.
7. Rendered at 128 by 96 from the front: do eyes, nose and mouth read
   as three distinct things?
8. Is any one part more realistic or more detailed than the rest?
9. Does anything read as a lump, a growth or an object stuck on?
10. From the front, does the muzzle or nose mass flow into the cheeks?
11. In each three-quarter view, is the far eye visible?
12. Against the previous checkpoint's renders, side by side: better or
    worse, part by part?
13. In a pure side view, does the profile have a step between the eyes,
    and does the eye show its iris edge plus a sliver of white?
14. Do tufts read as fur with a direction from front, side and back?
15. Walk the camera around at eye level (azimuth 0, 20, 45, 60, 90, 135,
    180). Does any angle show a feature reading wrong?

With an opening mouth, add:

16. At the closed value, name every difference from the version before
    the mouth opened.
17. At a quarter, half and full open, from the front, three-quarter,
    side and from below looking up into the mouth: any hole,
    see-through, flat cut face, skin colour inside, interior colour
    outside, floating line, or tooth through a lip?
18. Count the teeth visible in each named render.
19. One word for the expression at half open.
20. From the side at full open: does the jaw have depth, and is
    anything left stationary beneath it?

## Across rounds

- **Keep a "must not change" list with numbers** (gaze angle, lid
  coverage, eye measurements, closed-state bounds) and re-measure it
  after every round.
- **A numeric target is a means.** If meeting it literally damages a
  quality on the check list, stop, report the conflict and propose a
  value.
- **Run the whole check list every round**, whatever the round's message
  asks for. After a context summary, re-read this page first.
- **Report what the render shows**, not what the graph should produce.

## Render cost

- Every distinct pose value in a `render_preview` call is a full
  rebuild of the head, and any graph edit discards all of them. A sheet
  at four jaw openings is four marches.
- A field that feeds several consumers is evaluated once per consumer
  at every sample. Build a moving part from the cheapest field that
  gives its shape, not from the whole head.
- A thin lid or lip needs a fine march, about 115 voxels across the
  cranium.
- Debug at a lower march resolution, with one pose and one or two
  cameras. Render the full pose sheet once per checkpoint, not once per
  edit. Confirm lines, lids and teeth at full resolution before
  reporting.
- Give small separate meshes (lining, nose, lash) their own march over
  their own small domain.

## Traps

- A `cond ? field : none` operand in an SDF or coloured union crashes
  the march with a nil pointer.
- The tapered-curve helper's `Samples` input has no default; left
  unset it yields an infinite field and an empty mesh.
- `render_preview`'s automatic pull-in can place the camera inside the
  mesh when the view is blocked.
- Equation subgraphs take scalars only.
- A coloured field cannot be transformed; paint that rides a moving
  part is built as field, transform, then colour.
- A UV sphere squashed flat shows its rows as stripes that look like an
  intersection. Raise its row and column counts.
- `render_preview` has no shadows or ambient occlusion, so sockets and
  lids look shallower than they will in a lit viewer.

## Sources

Style level:
- [Quantifying eeriness in virtual characters (phys.org, 2009)](https://phys.org/news/2009-09-scary-real-quantify-eeriness-virtual.pdf)
- [To Stylize or not to Stylize (2015)](https://ls7-gv.cs.tu-dortmund.de/publications/2015-stylize.pdf)
- [Fursuit construction (WikiFur)](https://wikifur.com/wiki/Fursuit_construction)
- [Fursuit beginner's guide: toony and kemono styles](https://dokidokifursuit.com/blogs/news/what-is-a-fursuit-beginner-s-guide-to-fursuit-heads-paws-tails-furry-costumes)

Eyes, lids and gaze:
- [The Eyes Have It: eye control for animated characters (SIGGRAPH 2017)](https://history.siggraph.org/wp-content/uploads/2022/09/2017-Talks-Lopez_The-Eyes-Have-It-Comprehensive-Eye-Control-for-Animated.pdf)
- [How animators open the window to the soul (shots.net)](https://www.shots.net/news/view/the-eyes-have-it-how-animators-open-the-window-to-the-soul)
- [How to Design Expressive Eyes (Clip Studio)](https://tips.clip-studio.com/en-us/articles/6552)
- [Animator Island on eyes](https://www.animatorisland.com/?p=1551)
- [The science of eyeballs (Game Developer)](https://gamedeveloper.com/design/the-science-of-eyeballs-in-y2k)
- [Flattened, squashed or otherwise nonspherical eyes (Animating with Blender)](https://www.oreilly.com/library/view/animating-with-blender/9780080928111/9780080928111_ch10lev2sec7.html)
- [How to rig flat eyes for stylized 3D characters (80.lv)](https://80.lv/articles/tutorial-how-to-rig-flat-eyes-for-stylized-3d-characters-in-blender)
- [Rig cartoon eyes (Maya tips course)](https://www.lynda.com/Maya-tutorials/Rig-cartoon-eyes/504000/559236-4.html)
- [Eyelid rigging thread (Polycount)](https://polycount.com/discussion/comment/2559194)
- [Need help with eyelids (Blender Artists)](https://blenderartists.org/t/need-help-with-eyelids/686848)
- [Sculpting other facial features (Maya getting started)](https://download.autodesk.com/us/maya/MAYA_2014_GettingStarted/files/Sculpting_a_NURBS_surface_Sculpting_other_facial_features.htm)

Head and muzzle construction:
- [Drawabox lesson 5: animal construction](https://drawabox.com/lesson/5/2)
- [Drawabox lesson 5: head construction steps](https://www.drawabox.com/lesson/5/3)
- [How to draw dogs and wolves and their anatomy (Tuts+)](https://design.tutsplus.com/articles/how-to-draw-animals-dogs-and-wolves-and-their-anatomy--vector-18350)
- [Zootopia production panel (Disney Animation)](https://media.disneyanimation.com/uploads/production/publication_asset/139/asset/ZootopiaProductionPanel.pdf)

Fur and tufts:
- [Blender Studio stylized character workflow: hair](https://studio.blender.org/training/stylized-character-workflow/5d3a1c874980f083715e40f4)
- [Grooming fur for Gizmo with Blender's hair system (80.lv)](https://80.lv/articles/grooming-fur-for-gremlins-gizmo-with-blender-s-hair-system)
- [Guide: sculpting stylized hair in ZBrush (80.lv)](https://80.lv/articles/guide-sculpting-stylized-hair-in-zbrush/)

Jaw and mouth interior:
- [Zootopia press day, part 4 (AllEars)](https://allears.net/2016/03/01/zootopia-press-day-part-4/)
- [Animal Nation Building (Animation Magazine)](https://animationmagazine.net/2016/02/animal-nation-building)
- [An Empirical Rig for Jaw Animation (Disney Research)](https://studios.disneyresearch.com/?p=38499)
- [Fixing a fursuit jaw hinge (Lemon8)](https://www.lemon8-app.com/@tombofnull/7462476043568595502?region=us)
- [Moving jaw tutorial](https://art.cleberg.net/post/tigristhelynx/Moving-Jaw-Tutorial-157423068)
- [Modeling the mouth area (Softimage docs)](https://download.autodesk.com/global/docs/softimage2014/en_us/files/face_modeling_ModelingtheMouthArea.htm)
- [Building the inside of the mouth (Learning Blender)](https://www.oreilly.com/library/view/learning-blender-a/9780133886283/ch07lev2sec14.html)
- [Teeth, gums and mouth interior detail (Tripo3D)](https://www.tripo3d.ai/blog/explore/hd-model-teeth-gums-and-mouth-interior-detail)
- [Blender Studio stylized character workflow: inner mouth](https://studio.blender.org/training/stylized-character-workflow/5dc4235ef7f24231f6f62cae)
- [Mouth, lips and teeth tutorial (Clip Studio)](https://tips.clip-studio.com/en-us/articles/5928)
- [How to draw a dog head (DragoArt)](https://www.dragoart.com/tut/how-to-draw-a-dog-head-8425)
