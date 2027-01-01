/*
 * What moves in Soundings. If you're here from View Source, hello! It's all in this
 * file and theme_soundings.css, as they were written, with no libraries.
 *
 * The page is finished without any of this. It's drawn in layers, each on a transparent
 * background, and the text is only text. /soundings has all of this, and other pages
 * have some of it:
 *
 *   1. One wave, which everything at the surface follows
 *   2. The gauge, where depth is time
 *   3. The torch, at night
 *   4. Marine snow
 *   5. Plankton
 *   6. The way back up
 *   7. The crew
 *   8. Buddies
 *   9. Wrecks
 *  10. Contact sheets
 *
 * Nothing runs while it's offscreen. For visitors who prefer reduced motion, the water is
 * drawn once and then left alone.
 */
(function() {
    'use strict';

    var root = document.documentElement;
    var still = window.matchMedia('(prefers-reduced-motion: reduce)');
    var water = find('water') || document.querySelector('.shutter_page');

    function find(name) { return document.querySelector('[data-' + name + ']'); }
    function clamp(x, low, high) { return Math.min(high, Math.max(low, x)); }
    function isNight() { return root.classList.contains('dark'); }

    /* Where an element is in the water, which starts at the horizon. */
    function place(element) {
        var a = element.getBoundingClientRect(), b = water.getBoundingClientRect();
        return { x: a.left - b.left, y: a.top - b.top, w: a.width, h: a.height };
    }

    /* Runs draw(seconds) for as long as an element's in view, at most 40 times a second. */
    function animate(element, draw) {
        var near = false, frame = 0, last = 0;

        function tick(now) {
            frame = 0;
            if (now - last > 24) {
                last = now;
                draw(still.matches ? 0 : now / 1000);
            }
            schedule();
        }

        function schedule() {
            if (near && !frame && !document.hidden && !still.matches) frame = requestAnimationFrame(tick);
        }

        new IntersectionObserver(function(entries) {
            near = entries[entries.length - 1].isIntersecting;
            schedule();
        }).observe(element);
        document.addEventListener('visibilitychange', schedule);
        still.addEventListener('change', function() { draw(0); schedule(); });
    }

    /* Scenes only move near the window. */
    var nearby = new IntersectionObserver(function(entries) {
        entries.forEach(function(entry) { entry.target.classList.toggle('is_near', entry.isIntersecting); });
    }, { rootMargin: '100px' });
    document.querySelectorAll('[data-scene]').forEach(function(scene) { nearby.observe(scene); });


    /*
     * 1. One wave
     *
     * The surface is a slow swell with smaller waves riding on it: length and height in
     * pixels, speed, and where it starts. They're slower than real ones of their size.
     *
     * Everything else follows from it. The boat and buoy are as high as it is where they
     * are, and lean with its slope. The water's edge is its height. And light is bent by
     * it on the way down: a crest is a lens that brings light together, and a trough
     * spreads it out. How strong a lens is depends on how sharply it's curved, so the
     * brightness of a shaft of light at some depth is only
     *
     *     1 / |1 + depth * REFRACTION * curvature|
     *
     * of the surface where the light came in (`focus` in the shader). Nobody drew the
     * shafts or decided where they go: they're in focus where the math says that they
     * are, and they slide across the reef because the wave does.
     */

    var WAVES = [
        [620, 9.0, 0.42, 0.4],
        [270, 4.4, -0.64, 2.1],
        [118, 2.1, 0.9, 4.4],
        [53, 0.45, -1.3, 1.2],
        [31, 0.15, 1.7, 3.3]
    ];

    function wave(x, t) {
        return WAVES.reduce(function(sum, w) {
            return sum + w[1] * Math.sin(x * 2 * Math.PI / w[0] + w[2] * t + w[3]);
        }, 0);
    }

    var VERTEX = 'attribute vec2 at; void main() { gl_Position = vec4(at, 0., 1.); }';

    var FRAGMENT = [
        'precision highp float;',
        'uniform vec2 size, torch, lamp;',
        'uniform float scale, time, band, night, torchOn;',
        'uniform vec4 boat, reef;', // x, y, width, height
        'uniform sampler2D seaArt, boatArt, reefArt;',

        // The same waves as WAVES, and the same sum.
        'float height(float x) {',
        '    return 0.' + WAVES.map(function(w) {
            return ' + ' + w[1].toFixed(3) + ' * sin(x * ' + (2 * Math.PI / w[0]).toFixed(6) + ' + ' + w[2].toFixed(3) + ' * time + ' + w[3].toFixed(3) + ')';
        }).join('') + ';',
        '}',

        // Its second derivative.
        'float curvature(float x) {',
        '    return 0.' + WAVES.map(function(w) {
            var k = 2 * Math.PI / w[0];
            return ' - ' + (w[1] * k * k).toFixed(7) + ' * sin(x * ' + k.toFixed(6) + ' + ' + w[2].toFixed(3) + ' * time + ' + w[3].toFixed(3) + ')';
        }).join('') + ';',
        '}',

        'float focus(float x, float depth) {',
        '    return 1. / (abs(1. + depth * .22 * curvature(x)) + .24);',
        '}',

        'void main() {',
        '    vec2 p = vec2(gl_FragCoord.x, size.y * scale - gl_FragCoord.y) / scale;',
        '    float edge = band - 8. + height(p.x);',

        // Above the water's edge, it's the painting of the sea, sliding around a little.
        '    if (p.y < edge) {',
        '        float near = p.y / band;',
        '        vec2 uv = vec2(p.x / size.x, near * .64);',
        '        uv.x += (sin(p.y * 1.1 + time * .9) + sin(p.y * .37 - time * .6)) * 1.6 * (.25 + near) / size.x;',
        '        uv.y += height(p.x * (2.2 - near) + 90.) * .006 * near;',
        '        vec3 color = texture2D(seaArt, uv).rgb;',

        // What's under the boat is the boat, upside down and in pieces.
        '        float below = p.y - boat.y - boat.w;',
        '        if (below > -2.) {',
        '            float shake = sin(below * 1.5 - time * 1.3) * (1. + below * .16) + sin(below * .55 + time * .8) * 2.;',
        '            vec2 at = vec2((p.x + shake - boat.x) / boat.z, 1. - .045 - max(below, 0.) * 2.6 / boat.w);',
        '            if (at.x > 0. && at.x < 1. && at.y > 0.) {',
        '                vec4 hull = texture2D(boatArt, at);',
        '                float pieces = smoothstep(-.5, .35, sin(below * 2.1 - time * .7 + sin(p.x * .06) * 1.6));',
        '                color = mix(color, hull.rgb / max(hull.a, .01) * mix(.66, .3, night), hull.a * pieces * .8 * (1. - near * .45));',
        '            }',
        '        }',

        // The lip, where it's cut: dark, with a bright line that comes and goes.
        '        float lip = edge - p.y;',
        '        color = mix(color, mix(vec3(.06, .33, .35), vec3(.03, .12, .19), night), smoothstep(13., 1., lip + 3. * sin(p.x * .045 + time * .3)) * .85);',
        '        float line = smoothstep(1.7, .7, abs(lip - 1.6)) * smoothstep(-.3, .6, sin(p.x * .021 + time * .17) + .5 * sin(p.x * .057));',
        '        color = mix(color, mix(vec3(1., .82, .62), vec3(.56, .68, .8), night), line * .8);',
        '        float contours = smoothstep(.8, .2, abs(lip - 6. - sin(p.x * .03 + time * .2) * 1.5)) + .6 * smoothstep(.8, .2, abs(lip - 10.5 - sin(p.x * .024 - time * .16) * 2.));',
        '        color += contours * smoothstep(-.1, .7, sin(p.x * .017 - time * .1)) * mix(vec3(.3, .36, .3), vec3(.1, .16, .24), night);',
        '        gl_FragColor = vec4(color, 1.) * smoothstep(0., 1.2, lip);',
        '        return;',
        '    }',

        // Under it, there's only light to add, so alpha stays at 0.
        '    float depth = p.y - edge;',
        '    float from = p.x + depth * .46;', // the sun's low on the right
        '    float shafts = focus(from, depth * .55 + 60.) * .6 + focus(from * 1.37 + 400., depth * .8) * .4;',
        '    shafts = pow(shafts * .72, 1.8);',
        '    float broad = .5 + .5 * sin(from * .0105 + 1.1 + time * .03) * sin(from * .0042 + 2.);',
        '    float right = smoothstep(.22, .6, p.x / size.x);',
        '    float light = shafts * broad * right * exp(-depth / 330.) * smoothstep(0., 40., depth) * smoothstep(size.y, size.y * .7, p.y) * .34;',

        // On coral, it's a net of bright lines instead, and it catches on what sticks out.
        '    vec2 uv = (p - reef.xy) / reef.zw;',
        '    float coral = 0.;',
        '    vec3 reefColor = vec3(0.);',
        '    if (uv.x > 0. && uv.x < 1. && uv.y > 0. && uv.y < 1.) {',
        '        vec4 art = texture2D(reefArt, uv);',
        '        coral = art.a * smoothstep(1., .8, uv.y);',
        '        reefColor = art.rgb;',
        '        float a = focus(from + 16. * sin(p.y * .021 + time * .25), 210. + depth * .3);',
        '        float b = focus(p.y * .9 - p.x * .5 + 13. * sin(p.x * .024 - time * .2), 230. + depth * .3);',
        '        float net = pow(a * b * .2, 1.25);',
        '        float catches = dot(art.rgb, vec3(.4, .4, .2));',
        '        light = mix(light, min(net, 1.5) * catches * exp(-depth / 620.) * .85, coral);',
        '    }',
        '    vec3 color = mix(vec3(.86, .93, .6), vec3(.22, .36, .55), night) * light * mix(1., .5, night);',
        '    color *= mix(vec3(1.), reefColor * 1.6, coral);',

        // The torch, from the diver's hand to where it's pointed.
        '    if (torchOn > 0.) {',
        '        vec2 beam = torch - lamp;',
        '        float far = length(beam);',
        '        beam /= far;',
        '        float along = dot(p - lamp, beam);',
        '        float across = abs(dot(p - lamp, vec2(-beam.y, beam.x)));',
        '        float wide = 4. + along * .2;',
        '        float cone = smoothstep(wide, wide * .15, across) * smoothstep(0., 10., along) * smoothstep(far * 1.15, far * .8, along);',
        '        color += vec3(1., .86, .6) * cone * (.06 + 10. / (along + 50.)) * torchOn * (1. - coral * .75);',
        '        color += vec3(1., .9, .7) * smoothstep(15., 0., length(p - lamp)) * torchOn;',
        '    }',
        '    gl_FragColor = vec4(color, 0.);',
        '}'
    ].join('\n');

    var sea = (function() {
        var canvas = find('light');
        if (!canvas) return null;

        // Only the buoy is on every page with a surface.
        var boat = find('boat'), buoy = find('buoy'), reef = find('reef'), shallows = find('shallows');
        var boatImage = boat && boat.querySelector('img'), reefImage = reef && reef.querySelector('.soundings_coral_day');
        var anyImage = boatImage || buoy.querySelector('img');
        var rope = boat && find('rope').querySelector('path');
        var NOWHERE = { x: -9999, y: -9999, w: 1, h: 1 };
        var gl = canvas.getContext('webgl', { alpha: true, antialias: false, premultipliedAlpha: true });
        var seas = {}, uniforms = {}, layout, ready = false;
        var BAND = 76, BAND_PHONE = 58; // --soundings-band in theme_soundings.css

        function measure() {
            // Without the boat's lean, which would otherwise be measured too.
            if (boat) boat.style.transform = '';
            buoy.style.transform = '';
            var b = boat ? place(boat) : NOWHERE, r = reef ? place(reef) : NOWHERE, y = place(buoy);
            var end = place(reef || shallows);
            layout = {
                band: window.innerWidth < 768 ? BAND_PHONE : BAND,
                boat: b, buoy: y, reef: r, lamp: null,
                height: Math.ceil(end.y + end.h), width: water.clientWidth
            };
            canvas.style.setProperty('--light-height', layout.height + 'px');
            if (!gl) return;
            // It's soft, so it doesn't need all of a dense screen's pixels.
            layout.scale = Math.min(window.devicePixelRatio || 1, 1.5, Math.sqrt(3.4e6 / (layout.width * layout.height)));
            canvas.style.height = layout.height + 'px';
            canvas.width = Math.round(layout.width * layout.scale);
            canvas.height = Math.round(layout.height * layout.scale);
            gl.viewport(0, 0, canvas.width, canvas.height);
        }

        function moor(t) {
            var b = layout.boat, y = layout.buoy;
            var bob = wave(y.x + y.w / 2, t) * .5;
            buoy.style.transform = 'translateY(' + bob.toFixed(2) + 'px) rotate(' + (bob * .018).toFixed(4) + 'rad)';
            if (!boat) return;

            var middle = b.x + b.w / 2;
            // It's too long for the small waves to move.
            var lift = (wave(middle - b.w * .3, t) + wave(middle, t) + wave(middle + b.w * .3, t)) / 3 * .42;
            var lean = (wave(middle + b.w * .35, t) - wave(middle - b.w * .35, t)) / (b.w * .7) * .55;
            boat.style.transform = 'translateY(' + lift.toFixed(2) + 'px) rotate(' + lean.toFixed(4) + 'rad)';

            // From the bow to the ring, and slack.
            var x1 = b.x + b.w * .985, y1 = b.y + b.h * .615 + lift + lean * b.w / 2;
            var x2 = y.x + y.w * .5, y2 = y.y + y.h * .12 + bob;
            rope.setAttribute('d', 'M' + x1.toFixed(1) + ' ' + y1.toFixed(1) + 'Q' + (x1 + (x2 - x1) * .35).toFixed(1) + ' ' + (Math.max(y1, y2) + 3 - lift * .4).toFixed(1) + ' ' + x2.toFixed(1) + ' ' + y2.toFixed(1));
        }

        function texture(unit, image) {
            var t = gl.createTexture();
            gl.activeTexture(gl.TEXTURE0 + unit);
            gl.bindTexture(gl.TEXTURE_2D, t);
            gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
            gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, image);
            [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T].forEach(function(p) { gl.texParameteri(gl.TEXTURE_2D, p, gl.CLAMP_TO_EDGE); });
            [gl.TEXTURE_MIN_FILTER, gl.TEXTURE_MAG_FILTER].forEach(function(p) { gl.texParameteri(gl.TEXTURE_2D, p, gl.LINEAR); });
            return t;
        }

        // Other art's on the page already, in whichever format and size the browser picked.
        // The sea is a background, so it's loaded here in the same ones.
        function loadSea() {
            var name = isNight() ? 'sea-night' : 'sea';
            if (!seas[name]) {
                var image = new Image();
                image.src = anyImage.currentSrc.replace(/[a-z]+(-small)?(\.\w+)$/, name + (window.innerWidth < 768 ? '-small' : '') + '$2');
                seas[name] = image.decode().then(function() { return texture(0, image); });
            }
            return seas[name].then(function(t) {
                gl.activeTexture(gl.TEXTURE0);
                gl.bindTexture(gl.TEXTURE_2D, t);
            });
        }

        function start() {
            var program = gl.createProgram();
            [[gl.VERTEX_SHADER, VERTEX], [gl.FRAGMENT_SHADER, FRAGMENT]].forEach(function(s) {
                var shader = gl.createShader(s[0]);
                gl.shaderSource(shader, s[1]);
                gl.compileShader(shader);
                if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(shader));
                gl.attachShader(program, shader);
            });
            gl.linkProgram(program);
            gl.useProgram(program);
            gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
            gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
            gl.enableVertexAttribArray(0);
            gl.bindAttribLocation(program, 0, 'at');
            gl.vertexAttribPointer(gl.getAttribLocation(program, 'at'), 2, gl.FLOAT, false, 0, 0);
            ['size', 'torch', 'lamp', 'scale', 'time', 'band', 'night', 'torchOn', 'boat', 'reef', 'seaArt', 'boatArt', 'reefArt'].forEach(function(name) {
                uniforms[name] = gl.getUniformLocation(program, name);
            });
            gl.uniform1i(uniforms.seaArt, 0);
            gl.uniform1i(uniforms.boatArt, 1);
            gl.uniform1i(uniforms.reefArt, 2);

            var blank = document.createElement('canvas');
            blank.width = blank.height = 1;
            return Promise.all([anyImage, boatImage, reefImage].map(function(image) { return image && image.decode(); })).then(function() {
                texture(1, boatImage || blank);
                texture(2, reefImage || blank);
                return loadSea();
            }).then(function() {
                ready = true;
                draw(still.matches ? 0 : performance.now() / 1000);
                canvas.classList.add('is_lit');
            });
        }

        function draw(t) {
            moor(t);
            var beam = torch.update(t);
            if (!ready) return;

            var l = layout, lamp = torch.lamp ? place(torch.lamp) : NOWHERE;
            var isTorchOn = torch.lamp && isNight();
            gl.uniform2f(uniforms.size, l.width, l.height);
            gl.uniform1f(uniforms.scale, l.scale);
            gl.uniform1f(uniforms.time, t);
            gl.uniform1f(uniforms.band, l.band);
            gl.uniform1f(uniforms.night, isNight() ? 1 : 0);
            gl.uniform4f(uniforms.boat, l.boat.x, l.boat.y, l.boat.w, l.boat.h);
            gl.uniform4f(uniforms.reef, l.reef.x, l.reef.y, l.reef.w, l.reef.h);
            gl.uniform2f(uniforms.lamp, lamp.x + lamp.w * .985, lamp.y + lamp.h * torch.level);
            gl.uniform2f(uniforms.torch, l.reef.x + beam.x * l.reef.w, l.reef.y + beam.y * l.reef.h);
            gl.uniform1f(uniforms.torchOn, isTorchOn ? 1 : 0);
            gl.drawArrays(gl.TRIANGLES, 0, 3);
        }

        function refresh() {
            measure();
            draw(still.matches ? 0 : performance.now() / 1000);
        }

        return {
            draw: draw,
            start: function() {
                refresh();
                if (gl) {
                    // Without it, the still underneath is what's there.
                    start().catch(function(error) { console.warn('soundings: no waves', error); });
                    canvas.addEventListener('webglcontextlost', function() {
                        ready = false;
                        canvas.classList.remove('is_lit');
                    });
                }
                new ResizeObserver(refresh).observe(water);
                new MutationObserver(function() {
                    if (ready) loadSea().then(refresh);
                }).observe(root, { attributes: true, attributeFilter: ['class'] });
                animate(canvas, draw);
            }
        };
    })();


    /*
     * 3. The torch (out of order, since the sea draws its beam)
     *
     * The reef at night is two pictures of the same coral: one that's nearly dark, and
     * over it, one where everything that hides during the day has come out, which is
     * masked to a circle of light. It goes wherever there's a pointer, or a finger, and
     * otherwise looks around on its own.
     */

    var torch = (function() {
        var reef = find('reef'), diver = find('diver');
        if (!reef) return { lamp: null, update: function() { return { x: 0, y: 0 }; } };

        var frogfish = reef.querySelector('.soundings_frogfish');
        var coral = reef.querySelector('.soundings_coral_night');
        var at = { x: .62, y: .58 }, want = null, until = 0;

        function aim(e) {
            if (!isNight()) return;
            var r = reef.getBoundingClientRect();
            var x = (e.clientX - r.left) / r.width, y = (e.clientY - r.top) / r.height;
            // Over the writing, it's left alone.
            if (x < .1 || x > 1.05 || y < 0 || y > 1) return;
            want = { x: x, y: y };
            until = performance.now() + 5000;
            if (still.matches) sea.draw(0);
        }
        document.addEventListener('pointermove', aim, { passive: true });
        document.addEventListener('pointerdown', aim, { passive: true });
        // A browser takes over from pointer events once a finger scrolls.
        document.addEventListener('touchmove', function(e) { aim(e.touches[0]); }, { passive: true });

        return {
            // Whoever's down there has it.
            get lamp() { return diver.querySelector('.soundings_' + (root.dataset.soundingsDiver || 'ned') + ' img'); },
            level: +diver.dataset.torch, // how far down the picture it is
            update: function(t) {
                if (!isNight()) return at;
                if (performance.now() > until) want = null;
                var goal = want || { x: .66 + .24 * Math.sin(t * .17 + .2), y: .56 + .24 * Math.sin(t * .23 + .4) };
                var speed = still.matches ? 1 : want ? .16 : .025;
                if (still.matches && !want) goal = { x: .62, y: .6 };
                at.x += (goal.x - at.x) * speed;
                at.y += (goal.y - at.y) * speed;
                coral.style.setProperty('--torch-x', (at.x * 100).toFixed(2) + '%');
                coral.style.setProperty('--torch-y', (at.y * 100).toFixed(2) + '%');
                frogfish.classList.toggle('is_found', Math.hypot(at.x - .845, at.y - .69) < .11);
                return at;
            }
        };
    })();


    /*
     * 2. The gauge
     *
     * The years on it are evenly spaced, but on /soundings, a year is as deep as what was
     * written in it, plus some water for each day without anything. So where the pointer
     * goes is worked out from the dates of the pieces above and below the middle of the
     * window, and dragging it goes the other way, from a date to somewhere on the page.
     */

    if (find('gauge')) (function() {
        var gauge = find('gauge'), scale = find('scale'), pointer = find('pointer'), label = find('pointer-label');
        var newest = +scale.dataset.newest, oldest = +scale.dataset.oldest;
        var links = Array.from(scale.querySelectorAll('[data-year]'));
        var marks = [], year = 0, dragging = false;

        if (!links.length) return;
        pointer.hidden = false;
        gauge.classList.add('has_pointer');

        // 2015-07-02 is about 2015.5.
        function toYears(date) {
            var day = new Date(date + 'T12:00:00Z'), y = day.getUTCFullYear();
            return y + (day - Date.UTC(y, 0, 1)) / (Date.UTC(y + 1, 0, 1) - Date.UTC(y, 0, 1));
        }

        function measure() {
            marks = Array.from(document.querySelectorAll('[data-date]')).map(function(entry) {
                var r = entry.getBoundingClientRect();
                return { y: r.top + window.scrollY + r.height * .6, years: toYears(entry.dataset.date) };
            });
        }

        function convert(value, from, to) {
            var i = marks.findIndex(function(m) { return from === 'y' ? m.y >= value : m.years <= value; });
            if (i === 0) return marks[0][to];
            if (i === -1) return marks[marks.length - 1][to];
            var a = marks[i - 1], b = marks[i];
            return a[to] + (b[to] - a[to]) * (value - a[from]) / ((b[from] - a[from]) || 1);
        }

        // What's being read is near the top of the window at the top of the page, and near
        // the bottom at the end, or the first and last pieces would never be.
        function reading() {
            var most = document.documentElement.scrollHeight - window.innerHeight;
            var first = Math.min(marks[0].y / window.innerHeight, .9);
            var last = clamp((marks[marks.length - 1].y - most) / window.innerHeight, .45, 1);
            var start = clamp(window.scrollY / (window.innerHeight * .8), 0, 1);
            var end = clamp(1 - (most - window.scrollY) / (window.innerHeight * .8), 0, 1);
            return window.scrollY + window.innerHeight * (.45 + (first - .45) * (1 - start) + (last - .45) * end);
        }

        function show(years) {
            var span = newest + 1 - oldest;
            pointer.style.transform = 'translateY(' + ((newest + 1 - years) / span * scale.clientHeight).toFixed(1) + 'px)';
            var now = clamp(Math.floor(years), oldest, newest);
            if (now === year) return;
            year = now;
            label.textContent = year;
            pointer.setAttribute('aria-valuenow', year);
            links.forEach(function(link) {
                +link.dataset.year === year ? link.setAttribute('aria-current', 'true') : link.removeAttribute('aria-current');
            });
        }

        function update() {
            if (!dragging) show(convert(reading(), 'y', 'years'));
        }

        // To the first piece of a year, or the next older one if it didn't have any.
        function go(target) {
            if (target >= newest) {
                window.scrollTo({ top: 0, behavior: still.matches ? 'auto' : 'smooth' });
                return;
            }
            var link = links.find(function(l) { return +l.dataset.year === clamp(target, oldest, newest); });
            var entry = document.getElementById(link.hash.slice(1));
            entry.scrollIntoView({ behavior: still.matches ? 'auto' : 'smooth' });
            settle(entry);
        }

        // Photos take up no space until they've loaded, so getting somewhere that's under
        // a lot of them moves it. This goes back to it until they have, or until the
        // visitor scrolls.
        var settling = 0;
        function settle(entry) {
            var until = performance.now() + 6000, since = 0, before = NaN;
            clearInterval(settling);
            settling = setInterval(function() {
                var y = window.scrollY;
                since = y === before ? since + 1 : 0;
                before = y;
                if (performance.now() > until) clearInterval(settling);
                // It's stopped there, so see if that's still the right place.
                if (since > 1) entry.scrollIntoView();
            }, 100);
        }
        ['wheel', 'touchstart', 'keydown', 'pointerdown'].forEach(function(name) {
            window.addEventListener(name, function() { clearInterval(settling); }, { capture: true, passive: true }); // before one starts
        });

        pointer.addEventListener('keydown', function(e) {
            var target = {
                ArrowDown: year - 1, ArrowLeft: year - 1, PageDown: year - 3, End: oldest,
                ArrowUp: year + 1, ArrowRight: year + 1, PageUp: year + 3, Home: newest
            }[e.key];
            if (target === undefined) return;
            e.preventDefault();
            // Going up from a year that was skipped would otherwise end up back at it.
            if (target > year) {
                var anchors = {};
                links.forEach(function(l) { anchors[l.dataset.year] = l.hash; });
                while (target < newest && anchors[target] === anchors[target - 1]) target++;
            }
            go(target);
        });

        var pressed = null;
        scale.addEventListener('pointerdown', function(e) {
            if (e.button) return;
            gauge.classList.add('is_sounding');
            pressed = { y: e.clientY, offset: e.target.closest('[data-pointer]') ? e.clientY - pointer.getBoundingClientRect().top - pointer.offsetHeight / 2 : 0 };
        });
        window.addEventListener('pointermove', function(e) {
            if (!pressed || (!dragging && Math.abs(e.clientY - pressed.y) < 4)) return;
            if (!dragging) {
                dragging = true;
                scale.setPointerCapture(e.pointerId);
            }
            var r = scale.getBoundingClientRect();
            var years = newest + 1 - clamp((e.clientY - pressed.offset - r.top) / r.height, 0, 1) * (newest + 1 - oldest);
            show(years);
            window.scrollTo(0, convert(years, 'years', 'y') - window.innerHeight * .45);
        });
        function release() {
            if (!pressed) return;
            pressed = null;
            gauge.classList.remove('is_sounding');
            // After the click that a drag ends with, which shouldn't follow a link.
            setTimeout(function() { dragging = false; update(); });
        }
        window.addEventListener('pointerup', release);
        window.addEventListener('pointercancel', release);
        scale.addEventListener('click', function(e) {
            if (dragging) { e.preventDefault(); return; }
            var link = e.target.closest('[data-year]');
            if (!link || e.metaKey || e.ctrlKey || e.shiftKey) return;
            e.preventDefault();
            go(+link.dataset.year);
        });
        scale.addEventListener('dragstart', function(e) { e.preventDefault(); });

        var queued = false;
        window.addEventListener('scroll', function() {
            if (queued) return;
            queued = true;
            requestAnimationFrame(function() { queued = false; update(); });
        }, { passive: true });
        new ResizeObserver(function() { measure(); update(); }).observe(water);
        document.fonts.ready.then(function() { measure(); update(); });
        measure();
        update();
    })();


    /*
     * 4. Marine snow
     *
     * What falls from everything living above, for months, until it lands. Each fleck has a
     * place in the water rather than in the window, and distant ones go by more slowly. The
     * deeper it is, the more there are, and the more of them that glow.
     */

    if (find('snow')) (function() {
        var canvas = find('snow'), context = canvas.getContext('2d'), box = canvas.parentElement;
        var flecks = [], width, height, scale;

        // The same every time, so that it's the same water.
        function random(seed) {
            var x = Math.sin(seed * 127.1) * 43758.5453;
            return x - Math.floor(x);
        }

        function resize() {
            width = canvas.clientWidth;
            height = canvas.clientHeight;
            scale = Math.min(window.devicePixelRatio || 1, 2);
            canvas.width = width * scale;
            canvas.height = height * scale;
            var count = Math.round(clamp(width * height / 7000, 60, 260));
            flecks = Array.from({ length: count }, function(_, i) {
                var near = Math.pow(random(i + 1), 3);
                return {
                    x: random(i + 301), y: random(i + 601), near: near, from: random(i + 901),
                    size: .5 + near * 1.5, glows: random(i + 1201) < .22, phase: random(i + 1501) * 6.28
                };
            });
        }

        function draw(t) {
            var r = box.getBoundingClientRect();
            var top = clamp(-r.top, 0, r.height - height);
            // An article stays at its own depth, however far down the page it is.
            var depth = +canvas.dataset.depth || clamp(top / (r.height - height), 0, 1);
            context.setTransform(scale, 0, 0, scale, 0, 0);
            context.clearRect(0, 0, width, height);
            flecks.forEach(function(f) {
                var seen = clamp((depth * 1.25 + .1 - f.from) * 4, 0, 1);
                if (!seen) return;
                var tall = height + 20;
                var y = ((f.y * tall + t * (3 + f.near * 7) - top * (.45 + f.near * .55)) % tall + tall) % tall - 10;
                var x = f.x * width + Math.sin(t * .11 + f.phase) * (6 + f.near * 14);
                var bright = .2 + f.near * .5;
                if (f.glows) {
                    bright = .25 + .7 * Math.pow(.5 + .5 * Math.sin(t * .5 + f.phase * 5), 4);
                    context.fillStyle = 'rgba(90, 190, 255, ' + (bright * seen * depth * .22).toFixed(3) + ')';
                    context.beginPath();
                    context.arc(x, y, f.size * 3.6, 0, 6.3);
                    context.fill();
                }
                context.fillStyle = (f.glows ? 'rgba(178, 228, 255, ' : 'rgba(205, 220, 225, ') + (bright * seen).toFixed(3) + ')';
                context.beginPath();
                context.arc(x, y, f.size, 0, 6.3);
                context.fill();
            });
        }

        resize();
        draw(0);
        new ResizeObserver(function() { resize(); draw(0); }).observe(canvas);
        window.addEventListener('scroll', function() { if (still.matches) draw(0); }, { passive: true });
        animate(canvas, draw);
    })();


    /*
     * 5. Plankton
     *
     * It blooms where there's the most to live on. On /fragments, what drifts by is from
     * the group at the top of the page, and there's as much of it as was written in the
     * year that's beside it, compared to the best one.
     */

    if (find('plankton')) (function() {
        var canvas = find('plankton'), context = canvas.getContext('2d'), box = canvas.parentElement;
        var drifters = Array.from(document.querySelectorAll('.soundings_resident_plankton img'));
        var years = [], most = 0, width, height, scale;

        function random(seed) {
            var x = Math.sin(seed * 91.7) * 24634.6345;
            return x - Math.floor(x);
        }

        function measure() {
            width = canvas.clientWidth;
            height = canvas.clientHeight;
            scale = Math.min(window.devicePixelRatio || 1, 2);
            canvas.width = width * scale;
            canvas.height = height * scale;
            var top = box.getBoundingClientRect().top;
            years = Array.from(document.querySelectorAll('.shutter_index h2')).map(function(heading) {
                var list = heading.nextElementSibling;
                return { y: heading.getBoundingClientRect().top - top, count: list.children.length };
            });
            most = Math.max.apply(null, years.map(function(year) { return year.count; }));
        }

        /* How much there is somewhere, from 0 to 1. It doesn't change all at once. */
        function bloom(y) {
            var i = years.findLastIndex(function(year) { return year.y <= y; });
            if (i < 0) return 0;
            var here = years[i], next = years[i + 1];
            return (next ? here.count + (next.count - here.count) * clamp((y - here.y) / (next.y - here.y), 0, 1) : here.count) / most;
        }

        function draw(t) {
            var r = box.getBoundingClientRect(), top = clamp(-r.top, 0, r.height - height);
            var tall = height + 260;
            context.setTransform(scale, 0, 0, scale, 0, 0);
            context.clearRect(0, 0, width, height);
            for (var i = 0; i < 46; i++) {
                var image = drifters[i % drifters.length];
                if (!image.complete || !image.naturalWidth) continue;
                var near = .35 + random(i + 1) * .65;
                var y = ((random(i + 101) * tall - top * near + t * (2 + near * 3)) % tall + tall) % tall - 130;
                var seen = clamp((bloom(top + y) * 1.04 - (i + 1) / 46) * 12, 0, 1);
                if (!seen) continue;
                var w = 26 + near * near * 78, h = w * image.naturalHeight / image.naturalWidth;
                context.save();
                context.globalAlpha = seen * (.25 + near * .6) * (isNight() ? .6 : .9);
                context.translate(random(i + 201) * width + Math.sin(t * .13 + i) * 14, y);
                context.rotate(Math.sin(t * .07 * (1.2 - near) + i * 2.4) * .5 + random(i + 301) * 6.28);
                context.drawImage(image, -w / 2, -h / 2, w, h);
                context.restore();
            }
        }

        measure();
        new ResizeObserver(function() { measure(); draw(0); }).observe(box);
        window.addEventListener('scroll', function() { if (still.matches) draw(0); }, { passive: true });
        drifters.forEach(function(image) { image.addEventListener('load', function() { draw(0); }); });
        animate(canvas, draw);
    })();


    /*
     * 6. The way back up
     *
     * A pulse of light goes from the repeater along the cable, which is what one is for,
     * and up the sounding line to the surface, and the window goes with it.
     */

    if (find('ascend')) (function() {
        var link = find('ascend'), pulse = find('pulse'), cable = find('cable-pulse'), line = find('line');
        var ascent = 0;

        function stop() {
            cancelAnimationFrame(ascent);
            pulse.style.opacity = 0;
            ['wheel', 'touchstart', 'keydown', 'pointerdown'].forEach(function(name) { window.removeEventListener(name, stop); });
        }

        link.addEventListener('click', function(e) {
            if (still.matches || !cable.animate || e.metaKey || e.ctrlKey || e.shiftKey) return;
            e.preventDefault();
            stop();

            cable.animate([
                { opacity: 1, strokeDashoffset: 5 },
                { opacity: 1, strokeDashoffset: -98 }
            ], { duration: 750, easing: 'cubic-bezier(.5, 0, .8, .6)' }).finished.then(function() {
                var from = window.scrollY, began = performance.now();
                var l = place(line), bottom = l.y + l.h, top = l.y;
                var took = clamp(from / 5, 1200, 3800);
                ['wheel', 'touchstart', 'keydown', 'pointerdown'].forEach(function(name) { window.addEventListener(name, stop, { passive: true }); });

                ascent = requestAnimationFrame(function rise(now) {
                    var p = clamp((now - began) / took, 0, 1);
                    var eased = p < .5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2;
                    window.scrollTo(0, from * (1 - eased));
                    pulse.style.transform = 'translateY(' + (bottom + (top - bottom) * eased) + 'px)';
                    pulse.style.opacity = Math.min(1, (1 - p) * 8);
                    if (p < 1) {
                        ascent = requestAnimationFrame(rise);
                    } else {
                        stop();
                        find('masthead').focus({ preventScroll: true });
                    }
                });
            });
        });
    })();


    /*
     * 7. The crew
     *
     * The frogfish on the reef signs everyone up, and hats come down from the boat for
     * them. Those for animals that aren't in view wait until they are. They're kept on
     * for other pages too, until the frogfish is asked again.
     *
     * Where a hat goes is in fractions of a picture: the middle of its cuff, x and y, and
     * how wide it is. Then how many degrees it's tilted, and 1 if its wearer faces right.
     */

    (function() {
        var HATS = {
            'anglerfish': [[.42, .28, .17, -16]],
            'anthias': [[.16, .34, .17, -26]],
            'anthias-2': [[.15, .36, .17, -26]],
            'argonaut': [[.285, .385, .12, 4]],
            'barreleye': [[.2, .3, .15, -22]],
            'blanket': [[.215, .41, .11, 6]],
            'coelacanth': [[.11, .31, .14, -18]],
            'combjelly': [[.1, .2, .17, -34]],
            'cuttlefish': [[.335, .32, .12, -6]],
            'dancer': [[.105, .48, .12, -6]],
            'dragonfish': [[.115, .125, .085, 2]],
            'dumbo': [[.3, .15, .25, -8]],
            'diver': [[.905, .17, .12, 28, 1]],
            'diver-astrid': [[.876, .135, .09, 20, 1]], // in front of her bun
            'diver-ned': [[.868, .12, .1, 14, 1]],
            'frogfish': [[.26, .28, .3, -14]],
            'gannet': [[.125, .82, .15, -44]],
            'ghostshark': [[.13, .36, .12, -10]],
            'gulper': [[.075, .07, .07, 14]],
            'hatchetfish': [[.89, .34, .19, 34, 1]],
            'helmet': [[.54, .06, .36, 0]],
            'jellyfish': [[.77, .045, .3, 10]],
            'jellyfish-far': [[.77, .045, .3, 10]],
            'lanternfish': [[.87, .37, .15, 10, 1]],
            'lionfish': [[.18, .4, .16, -20]],
            'manta': [[.2, .56, .14, -14]],
            'nautilus': [[.47, .34, .18, -28]],
            'oarfish': [[.035, .5, .07, -30]],
            'octopus': [[.785, .08, .1, 12]],
            'reader': [[.42, .1, .28, 2]],
            'resting-astrid': [[.535, .318, .48, 13, 1]], // down on her forehead
            'resting-ned': [[.44, .15, .42, -4]],
            'sanderlings': [[.055, .26, .045, 0], [.25, .2, .045, 0], [.445, .12, .045, 0], [.635, .16, .045, 0], [.835, .2, .045, 0]],
            'seadragon': [[.2, .25, .11, 4]],
            'shark': [[.12, .59, .14, -18]],
            'squid': [[.43, .1, .46, 0]],
            'sunfish': [[.2, .32, .2, -30]],
            'thresher': [[.07, .47, .09, -12]],
            'turtle': [[.075, .27, .12, -4]],
            'vampire': [[.14, .12, .22, -26]],
            'whale': [[.1, .54, .13, -12], [.408, .86, .055, -10]]
        };

        var frogfish = find('frogfish'), hats = [], isCrew = false;

        // They fall once whoever they're for is in view.
        var arrivals = new IntersectionObserver(function(entries) {
            entries.forEach(function(entry) {
                if (!entry.isIntersecting) return;
                arrivals.unobserve(entry.target);
                entry.target.hats.forEach(function(hat, i) {
                    setTimeout(function() {
                        // Unless they've changed their minds since.
                        if (!hat.classList.contains('is_leaving')) hat.classList.add('is_worn', 'is_falling');
                    }, 250 + Math.random() * 900 + i * 180);
                });
            });
        }, { threshold: .35 });

        function dress(isNew) {
            document.querySelectorAll('img[src*="/themes/soundings/"]').forEach(function(image) {
                var name = image.getAttribute('src').match(/([a-z0-9-]+)\.webp$/);
                var places = name && HATS[name[1]], box = image.offsetParent;
                // The second picture of the jellyfish is only the light on it.
                if (!places || !box || image.hats || image.closest('.soundings_jellyfish_light')) return;
                image.hats = places.map(function(at) {
                    var hat = document.createElement('span'), cap = document.createElement('img');
                    hat.className = 'soundings_hat';
                    hat.setAttribute('aria-hidden', 'true');
                    hat.style.left = (image.offsetLeft + at[0] * image.offsetWidth) / box.offsetWidth * 100 + '%';
                    hat.style.top = (image.offsetTop + at[1] * image.offsetHeight) / box.offsetHeight * 100 + '%';
                    hat.style.width = at[2] * image.offsetWidth / box.offsetWidth * 100 + '%';
                    hat.style.transform = 'rotate(' + at[3] + 'deg)' + (at[4] ? ' scaleX(-1)' : '');
                    cap.src = '/assets/images/themes/soundings/beanie.webp';
                    cap.alt = '';
                    hat.append(cap);
                    box.append(hat);
                    hats.push(hat);
                    if (!isNew || still.matches) hat.classList.add('is_worn');
                    return hat;
                });
                if (isNew && !still.matches && image !== mascot()) arrivals.observe(image);
            });
        }

        function mascot() { return frogfish && frogfish.querySelector('img'); }

        function undress() {
            var leaving = hats;
            hats = [];
            arrivals.disconnect();
            document.querySelectorAll('img').forEach(function(image) { delete image.hats; });
            leaving.forEach(function(hat) { hat.classList.add('is_leaving'); });
            setTimeout(function() { leaving.forEach(function(hat) { hat.remove(); }); }, still.matches ? 0 : 750);
        }

        // A frogfish swallows faster than anything else with a spine, in about 6 ms.
        function gulp() {
            if (still.matches || !frogfish.animate) return;
            frogfish.animate([
                { scale: '1 1' },
                { scale: '.9 1.12', offset: .22 },
                { scale: '1.24 .9', offset: .32 },
                { scale: '.97 1.04', offset: .6 },
                { scale: '1 1' }
            ], { duration: 620, easing: 'ease-out' });
            for (var i = 0; i < 9; i++) (function(i) {
                var bubble = document.createElement('i');
                var size = 4 + Math.random() * 9;
                bubble.className = 'soundings_burp';
                bubble.style.width = size + 'px';
                frogfish.append(bubble);
                bubble.animate([
                    { opacity: 0, transform: 'scale(.3)' },
                    { opacity: 1, offset: .15 },
                    { opacity: .9, offset: .8 },
                    { opacity: 0, transform: 'translate(' + (-50 + Math.random() * 60) + 'px, ' + (-110 - Math.random() * 120) + 'px)' }
                ], { duration: 1500 + Math.random() * 1200, delay: 180 + i * 45, fill: 'both', easing: 'ease-out' }).finished.then(function() { bubble.remove(); });
            })(i);
        }

        function remember(isOn) {
            isCrew = isOn;
            if (isOn) localStorage.setItem('soundings_crew', 'on');
            else localStorage.removeItem('soundings_crew');
            if (frogfish) frogfish.setAttribute('aria-pressed', String(isOn));
        }

        if (frogfish) frogfish.addEventListener('click', function() {
            remember(!isCrew);
            gulp();
            if (!isCrew) { undress(); return; }
            dress(true);
            // Its own was in its mouth.
            mascot().hats.forEach(function(hat) {
                hat.classList.add('is_worn');
                if (!still.matches && hat.animate) hat.firstChild.animate([
                    { transform: 'translate(-40%, 90%) scale(.1) rotate(-200deg)' },
                    { transform: 'translate(0, -75%) scale(1.15) rotate(12deg)', offset: .55 },
                    { transform: 'none' }
                ], { duration: 700, delay: 190, fill: 'backwards', easing: 'ease-in-out' });
            });
        });

        // What's shown, and where it is, depends on how wide the window is.
        var width = window.innerWidth;
        window.addEventListener('resize', function() {
            if (!isCrew || window.innerWidth === width) return;
            width = window.innerWidth;
            arrivals.disconnect();
            hats.forEach(function(hat) { hat.remove(); });
            hats = [];
            document.querySelectorAll('img').forEach(function(image) { delete image.hats; });
            dress(false);
        });

        // Someone who wasn't on the page before is, without theirs.
        document.addEventListener('soundings:swap', function() { if (isCrew) dress(false); });

        // Neither is the anglerfish in search's popup, until it's opened.
        var search = document.getElementById('search_modal');
        if (search) new MutationObserver(function() {
            if (isCrew && !search.classList.contains('hidden')) dress(false);
        }).observe(search, { attributes: true, attributeFilter: ['class'] });

        if (localStorage.getItem('soundings_crew') === 'on') {
            remember(true);
            dress(false);
        }
    })();


    /*
     * 8. Buddies
     *
     * Nobody dives alone, so there are two of them: one in the water, and one resting on
     * the boat. Clicking either swaps them. Whoever's on the boat goes over the side and
     * sinks to where the other was, who's swum up to it. It's remembered for next time.
     */

    if (find('resting')) (function() {
        var resting = find('resting'), diver = find('diver'), isBusy = false;
        var LABELS = {
            astrid: "Swap divers. Astrid's diving, and Ned's resting on the boat.",
            ned: "Swap divers. Ned's diving, and Astrid's resting on the boat."
        };

        function who() { return root.dataset.soundingsDiver === 'astrid' ? 'astrid' : 'ned'; }
        function other(name) { return name === 'ned' ? 'astrid' : 'ned'; }
        function person(box, name) { return box.querySelector('.soundings_' + name); }

        function set(name) {
            root.dataset.soundingsDiver = name;
            localStorage.setItem('soundings_diver', name);
            resting.setAttribute('aria-label', LABELS[name]);
            document.dispatchEvent(new CustomEvent('soundings:swap'));
            if (sea && still.matches) sea.draw(0);
        }

        // The two who can't be seen aren't downloaded until they might be.
        function fetchOthers() {
            [person(diver, other(who())), person(resting, who())].forEach(function(p) { p.querySelector('img').loading = 'eager'; });
        }

        function splash(box, left, top, count) {
            for (var i = 0; i < count; i++) (function(i) {
                var bubble = document.createElement('i');
                bubble.className = 'soundings_burp';
                bubble.style.cssText = 'left:' + (left + Math.random() * 26 - 13) + '%;top:' + top + '%;width:' + (3 + Math.random() * 8) + 'px';
                box.append(bubble);
                bubble.animate([
                    { opacity: 0, transform: 'scale(.4)' },
                    { opacity: .95, offset: .15 },
                    { opacity: 0, transform: 'translate(' + (Math.random() * 40 - 20) + 'px, ' + (-50 - Math.random() * 90) + 'px)' }
                ], { duration: 900 + Math.random() * 1000, delay: i * 45, fill: 'both', easing: 'ease-out' }).finished.then(function() { bubble.remove(); });
            })(i);
        }

        function swap() {
            if (isBusy) return;
            var down = who(), up = other(down);
            fetchOthers();
            if (still.matches || !resting.animate) { set(up); return; }
            isBusy = true;

            // From where the diver is to just under the boat.
            var a = diver.getBoundingClientRect(), b = resting.getBoundingClientRect();
            var x = b.left + b.width / 2 - a.left - a.width / 2, y = b.bottom - a.top;
            // On a phone it's a long way down, so only some of it's shown.
            x = clamp(x * .8, -a.width, a.width);
            y = Math.max(y * .7, -a.width);
            var under = 'translate(' + x.toFixed() + 'px, ' + y.toFixed() + 'px) ';
            var images = [person(diver, up), person(resting, down)].map(function(p) { return p.querySelector('img').decode().catch(function() {}); });

            // Up on the rail, and over it.
            person(resting, up).animate([
                { transform: 'none' },
                { transform: 'translateY(-16%) rotate(-3deg)', offset: .4, easing: 'ease-in' },
                { transform: 'translate(14%, 104%) rotate(16deg)' }
            ], { duration: 560, easing: 'ease-out', fill: 'forwards' });
            person(diver, down).animate([
                { transform: 'none', opacity: 1 },
                { opacity: 1, offset: .55 },
                { transform: under + 'rotate(-34deg) scale(.8)', opacity: 0 }
            ], { duration: 1050, easing: 'cubic-bezier(.5, 0, .8, .7)', fill: 'forwards' });

            Promise.all(images.concat(new Promise(function(done) { setTimeout(done, 1050); }))).then(function() {
                [person(resting, up), person(diver, down)].forEach(function(p) { p.getAnimations().forEach(function(animation) { animation.cancel(); }); });
                set(up);
                splash(diver, 50 + x / a.width * 100, y / a.height * 100 + 30, 12);
                person(resting, down).animate([
                    { transform: 'translateY(104%)' },
                    { transform: 'translateY(-5%)', offset: .7 },
                    { transform: 'none' }
                ], { duration: 640, delay: 260, easing: 'ease-out', fill: 'backwards' });
                return person(diver, up).animate([
                    { transform: under + 'rotate(38deg) scale(.8)', opacity: 0 },
                    { opacity: 1, offset: .25 },
                    { transform: 'none', opacity: 1 }
                ], { duration: 1700, easing: 'cubic-bezier(.2, .6, .2, 1)' }).finished;
            }).then(function() { isBusy = false; }, function() { isBusy = false; });
        }

        resting.setAttribute('aria-label', LABELS[who()]);
        resting.addEventListener('click', swap);
        resting.addEventListener('pointerenter', fetchOthers);
        resting.addEventListener('focus', fetchOthers);
        diver.addEventListener('click', swap);
    })();


    /*
     * 9. Wrecks
     *
     * The camera and the cross on the sea floor are only links to the other themes. This
     * is how one leaves by them: with a picture taken, or with the lights going out.
     */

    document.querySelectorAll('[data-wreck]').forEach(function(wreck) {
        wreck.addEventListener('click', function(e) {
            if (still.matches || !wreck.animate || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
            e.preventDefault();

            var cover = document.createElement('div');
            cover.className = 'soundings_leaving soundings_leaving_' + wreck.dataset.wreck;
            document.body.append(cover);

            var leaving = wreck.dataset.wreck === 'shutter' ?
                cover.animate([{ opacity: 0 }, { opacity: 1, offset: .16 }, { opacity: 1 }], { duration: 420, fill: 'forwards' }) :
                cover.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 220, easing: 'ease-in', fill: 'forwards' });
            leaving.finished.then(function() { window.location.href = wreck.href; });
            // For coming back to this page as it was left.
            window.addEventListener('pageshow', function() { cover.remove(); });
        });
    });


    /*
     * 10. Contact sheets
     *
     * At night, the plates on /sequences are lit by a torch, which is a hole in the dark
     * that's over them, wherever the pointer is.
     */

    var closing = new IntersectionObserver(function(entries) {
        entries.forEach(function(entry) {
            if (!entry.isIntersecting) return;
            closing.unobserve(entry.target);
            entry.target.classList.add('is_close'); // which downloads its paper
        });
    }, { rootMargin: '1500px' });
    document.querySelectorAll('.sequences_sheet').forEach(function(sheet) { closing.observe(sheet); });

    document.querySelectorAll('.sequences_frames').forEach(function(frames) {
        frames.addEventListener('pointermove', function(e) {
            if (!isNight() || e.pointerType === 'touch') return;
            var r = frames.getBoundingClientRect();
            frames.style.setProperty('--torch-x', (e.clientX - r.left).toFixed() + 'px');
            frames.style.setProperty('--torch-y', (e.clientY - r.top).toFixed() + 'px');
        }, { passive: true });
    });

    if (sea) sea.start();
})();
