/*
 * The Night Service theme (see docs/themes.md). Loaded by its cover, and by
 * views/_sleeper_head.tmpl.html for visitors who have it on. The cover's train is in
 * views/_sleeper_scene.tmpl.html, and it only uses the lettering from here.
 *
 * - Titles, drawn a pixel at a time over the real text.
 * - The view at the top: the inside of the train, with the same mountains going by
 *   as on the cover, or for a single piece of writing, the train far away.
 * - The train, going past at the foot of the page.
 * - The days that atoms were published on, as the windows of a grand hotel, and
 *   charts, as mountains.
 * - Where a reader is along a table of contents, which is a line with stops.
 * - A ticket for getting back to a piece that was left halfway through.
 *
 * Scenes are drawn like the cover's (views/_sleeper_scene.tmpl.html): as one tiny
 * picture, enlarged by a whole number, so that everything's on one grid of pixels.
 */
(function() {
    var root = document.documentElement;
    if (!root.classList.contains('theme_sleeper')) return;

    var BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5].map(function(n) { return n / 16; });
    function bayer(x, y) { return BAYER[(y & 3) * 4 + (x & 3)]; }
    function getMode() { return root.classList.contains('dark') ? 'night' : 'day'; }
    function rgb(hex) { return [1, 3, 5].map(function(i) { return parseInt(hex.slice(i, i + 2), 16); }); }

    // Calls back when day turns to night, and the other way.
    function onMode(callback) {
        var was = getMode();
        new MutationObserver(function() {
            if (!root.classList.contains('theme_sleeper') || was === getMode()) return;
            was = getMode();
            callback();
        }).observe(root, { attributes: true, attributeFilter: ['class'] });
    }

    /*
     * Lettering
     *
     * The text is still there, and can be selected, but it's clear. Each of its
     * letters is drawn over itself on a grid of pixels, and shaded like metal.
     */

    var METAL = {
        night: { face: ['#fffaec', '#fdf0d2', '#f6dfb2', '#e8c485', '#cf9f5a'], edge: '#ffffff', under: '#8a5a2c', shadow: '#000000' },
        day: { face: ['#4a4470', '#38335a', '#2a2647', '#211d39', '#1a162d'], edge: '#8d83b8', under: '#0f0c1c', shadow: '#dccaa9' },
        moon: { face: ['#fffbe6', '#ffe7a3', '#ffc95c', '#e89a34', '#b8692a'], edge: '#ffffff', under: '#7a3f1c', shadow: null },
    };

    function letter(element) {
        var canvas = document.createElement('canvas');
        canvas.className = 'sleeper_lettering';
        canvas.dataset.sleeperOnly = '';
        canvas.setAttribute('aria-hidden', 'true');
        var text = element.textContent; // before there's a canvas in it

        function draw() {
            canvas.remove();
            element.classList.remove('sleeper_lettered');
            var style = getComputedStyle(element);
            var ratio = window.devicePixelRatio || 1;
            var fontSize = parseFloat(style.fontSize);
            var pixel = Math.max(1, Math.round(ratio * fontSize / 46)) / ratio;
            var box = element.getBoundingClientRect();
            var pad = Math.ceil(fontSize * .2 / pixel);
            var width = Math.ceil(box.width / pixel) + pad * 2;
            var height = Math.ceil(box.height / pixel) + pad * 2;
            if (!box.width || width * height > 4e6) return;

            var small = document.createElement('canvas');
            small.width = width;
            small.height = height;
            var ctx = small.getContext('2d', { willReadFrequently: true });
            var walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
            var upper = style.textTransform === 'uppercase';
            var layers = { face: null, moon: null };
            var lines = {}; // where the top of the capitals is, by where the letters end

            ['face', 'moon'].forEach(function(layer) {
                ctx.clearRect(0, 0, width, height);
                ctx.font = style.fontWeight + ' ' + fontSize / pixel + 'px ' + style.fontFamily;
                ctx.textBaseline = 'alphabetic';
                ctx.lineWidth = fontSize / pixel * .018;
                var any = false;
                walker.currentNode = element;
                while (walker.nextNode()) {
                    var node = walker.currentNode;
                    var isMoon = node.parentElement !== element && element.classList.contains('sleeper_title');
                    if (isMoon !== (layer === 'moon')) continue;
                    for (var i = 0; i < node.length; i++) {
                        if (/\s/.test(node.data[i])) continue;
                        var range = document.createRange();
                        range.setStart(node, i);
                        range.setEnd(node, i + 1);
                        var place = range.getBoundingClientRect();
                        var character = upper ? node.data[i].toUpperCase() : node.data[i];
                        var size = ctx.measureText(character);
                        var base = Math.round((place.top + place.height / 2 - box.top) / pixel + pad + (size.fontBoundingBoxAscent - size.fontBoundingBoxDescent) / 2);
                        var x = (place.left - box.left) / pixel + pad;
                        ctx.fillText(character, x, base);
                        ctx.strokeText(character, x, base);
                        lines[base] = base - Math.round(ctx.measureText('H').actualBoundingBoxAscent);
                        any = true;
                    }
                }
                layers[layer] = any ? ctx.getImageData(0, 0, width, height).data : null;
            });

            var out = ctx.createImageData(width, height);
            var bases = Object.keys(lines).map(Number).sort(function(a, b) { return a - b; });
            function put(x, y, color) {
                if (x < 0 || y < 0 || x >= width || y >= height) return;
                var at = (y * width + x) * 4;
                out.data[at] = color[0];
                out.data[at + 1] = color[1];
                out.data[at + 2] = color[2];
                out.data[at + 3] = 255;
            }
            ['shadow', 'face'].forEach(function(pass) {
                ['face', 'moon'].forEach(function(layer) {
                    var data = layers[layer];
                    var metal = METAL[layer === 'moon' ? 'moon' : getMode()];
                    if (!data || pass === 'shadow' && !metal.shadow) return;
                    var face = metal.face.map(rgb);
                    var edge = rgb(metal.edge);
                    var under = rgb(metal.under);
                    var shadow = metal.shadow && rgb(metal.shadow);
                    function solid(x, y) { return x >= 0 && y >= 0 && x < width && y < height && data[(y * width + x) * 4 + 3] > 118; }
                    for (var y = 0; y < height; y++) {
                        for (var x = 0; x < width; x++) {
                            if (!solid(x, y)) continue;
                            if (pass === 'shadow') {
                                put(x + 1, y + 1, shadow);
                                put(x + 1, y + 2, shadow);
                                continue;
                            }
                            var base = bases.find(function(b) { return y <= b + 3; }) || bases[bases.length - 1];
                            var down = (y - lines[base]) / Math.max(1, base - lines[base]);
                            var step = Math.floor(Math.max(0, Math.min(.999, down)) * (face.length - 1) + bayer(x, y) * .9);
                            put(x, y, !solid(x, y - 1) ? edge : !solid(x, y + 1) ? under : face[Math.min(face.length - 1, step)]);
                        }
                    }
                });
            });
            ctx.putImageData(out, 0, 0);

            canvas.width = width * Math.round(pixel * ratio);
            canvas.height = height * Math.round(pixel * ratio);
            var screen = canvas.getContext('2d');
            screen.imageSmoothingEnabled = false;
            screen.drawImage(small, 0, 0, canvas.width, canvas.height);
            canvas.style.width = width * pixel + 'px';
            canvas.style.height = height * pixel + 'px';
            canvas.style.top = -pad * pixel + 'px';
            // Letters like H have space before them, which at this size looks like a
            // title that doesn't line up with the text under it.
            var inset = 0;
            if (layers.face && !element.matches('.sleeper_title')) {
                inset = width;
                for (var at = 3; at < layers.face.length; at += 4) {
                    if (layers.face[at] > 118) inset = Math.min(inset, (at >> 2) % width);
                }
                inset = Math.max(0, inset - pad);
            }
            canvas.style.left = -(pad + inset) * pixel + 'px';
            element.appendChild(canvas);
            element.classList.add('sleeper_lettered');
        }

        var waiting = null;
        function soon() {
            clearTimeout(waiting);
            waiting = setTimeout(function() { if (root.classList.contains('theme_sleeper')) draw(); }, 60);
        }
        var style = getComputedStyle(element);
        document.fonts.load(style.fontWeight + ' ' + style.fontSize + ' ' + style.fontFamily.split(',')[0], text).then(draw);
        onMode(draw);
        new ResizeObserver(soon).observe(element);
    }

    // Not the titles of single pieces, which can be long, and have to be easy to read.
    document.querySelectorAll('.sleeper_title, .shutter_hero .shutter_headline:not(.shutter_headline_long), .issue-list, .sleeper_board_head h2').forEach(function(element) {
        letter(element.matches('.issue-list') ? document.querySelector('#nanoglyph, #passages') : element);
    });

    if (root.classList.contains('sleeper_cover')) return;

    var still = window.matchMedia('(prefers-reduced-motion: reduce)');
    var paused = localStorage.getItem('sleeper_paused') === 'on';
    var SPEED = 92; // pixels a second, like on the cover

    // Where to look in each interior when there isn't room for all of it.
    var FOCUS = { reading: 385, writing: 385, dining: 385, mail: 322, camera: 385, luggage: 402, berth: 400, cab: 330, corridor: 394 };

    var pictures = {};
    function load(name) {
        pictures[name] = pictures[name] || (function() {
            var image = new Image();
            image.src = '/assets/images/themes/sleeper/' + name + '.webp';
            return image.decode().then(function() { return image; });
        })();
        return pictures[name];
    }

    // A canvas that's drawn to in the scene's pixels. draw(ctx, width, height, art, mode)
    // is given art by the names in files(mode), once they've loaded.
    // options.size can say how large a pixel is, and how many of them there are.
    function makeScene(canvas, files, draw, options) {
        var screen = canvas.getContext('2d');
        var small = document.createElement('canvas');
        var ctx = small.getContext('2d');
        var art = null;
        var mode = null;
        var visible = false;
        var frame = null;
        var last = 0;
        var scene = { clock: 0, moves: function() { return true; } };

        function render() {
            if (!art || !small.width) return;
            ctx.clearRect(0, 0, small.width, small.height);
            draw(ctx, small.width, small.height, art, mode, scene);
            screen.imageSmoothingEnabled = false;
            screen.clearRect(0, 0, canvas.width, canvas.height);
            screen.drawImage(small, 0, 0, canvas.width, canvas.height);
        }

        function tick(now) {
            frame = null;
            if (!moving()) return;
            frame = requestAnimationFrame(tick);
            if (now - last < 15) return;
            scene.clock += Math.min(.1, (now - last) / 1000);
            last = now;
            render();
        }

        function moving() {
            return art && visible && !paused && !still.matches && !document.hidden && canvas.isConnected && scene.moves();
        }

        scene.start = function() {
            if (moving() && frame === null) {
                last = performance.now();
                frame = requestAnimationFrame(tick);
            } else {
                render();
            }
        };

        scene.resize = function() {
            var box = canvas.parentElement.getBoundingClientRect();
            var ratio = window.devicePixelRatio || 1;
            var wanted = box.width < 700 ? 228 : Math.min(768, box.width / 1.6);
            var size = Math.max(1, Math.round(Math.min(box.width * ratio / wanted, 2.5 * ratio)));
            var wants = options && options.size(box, ratio);
            if (wants) size = wants.pixel;
            small.width = wants ? wants.width : Math.ceil(box.width * ratio / size);
            small.height = wants ? wants.height : Math.ceil(box.height * ratio / size);
            canvas.width = small.width * size;
            canvas.height = small.height * size;
            canvas.style.width = canvas.width / ratio + 'px';
            canvas.style.height = canvas.height / ratio + 'px';
            scene.pixel = size / ratio;
            render();
        };

        function setMode() {
            var wanted = getMode();
            if (wanted === mode || !visible) return;
            var names = files(wanted);
            Promise.all(names.map(load)).then(function(images) {
                if (wanted !== getMode()) return;
                mode = wanted;
                art = {};
                names.forEach(function(name, i) { art[name.replace(/-(day|night)$/, '')] = images[i]; });
                canvas.classList.add('sleeper_ready');
                scene.start();
            });
        }

        new MutationObserver(setMode).observe(root, { attributes: true, attributeFilter: ['class'] });
        new IntersectionObserver(function(entries) {
            visible = entries[entries.length - 1].isIntersecting;
            setMode();
            scene.start();
        }, { rootMargin: '100px' }).observe(canvas.parentElement);
        document.addEventListener('visibilitychange', scene.start);
        still.addEventListener('change', scene.start);
        new ResizeObserver(scene.resize).observe(canvas.parentElement);
        scene.resize();
        scenes.push(scene);
        return scene;
    }
    var scenes = [];

    function make(tag, className, before) {
        var element = document.createElement(tag);
        element.className = className;
        element.dataset.sleeperOnly = '';
        element.dataset.searchSkip = '';
        if (before) before.parentElement.insertBefore(element, before);
        return element;
    }

    function repeat(ctx, image, x, y, width) {
        for (x = -((x % image.width + image.width) % image.width); x < width; x += image.width) ctx.drawImage(image, Math.floor(x), y);
    }

    /*
     * The view
     */

    var view = root.dataset.sleeperView;
    var box = make('div', 'sleeper_view', document.body.firstElementChild);
    box.setAttribute('aria-hidden', 'true');
    var canvas = box.appendChild(document.createElement('canvas'));

    // Snow outside, which is only ever a few pixels.
    var flakes = Array.from({ length: 70 }, function(_, i) { return { x: i * 97.3 % 1000, y: i * 61.7 % 300, speed: .7 + i % 5 * .16, fall: 9 + i % 7 * 3 }; });

    function drawInterior(ctx, width, height, art, mode, scene) {
        var room = art['in-' + view];
        var distance = scene.clock * SPEED;
        var top = height - room.height; // where the picture starts, usually above the view
        var left = width > room.width ? (width - room.width) / 2 : Math.max(width - room.width, Math.min(0, width / 2 - FOCUS[view]));
        left = Math.floor(left);

        // Outside, a little further down than on the cover, to be in the windows.
        ctx.drawImage(art.sky, left - 384, top + 20);
        repeat(ctx, art.peaks, distance * .006 - left + 40, top + 22, width);
        repeat(ctx, art.hills, distance * .045 - left + 130, top + 14, width);
        repeat(ctx, art.firs, distance * .34 - left + 210, top - 34, width);

        // What's right beside the track: a mast goes by every few seconds.
        for (var x = 900 - distance % 900; x < width + 60; x += 900) {
            ctx.drawImage(art.mast, Math.floor(x) - 58, top + 62);
            ctx.drawImage(art.mast, 0, art.mast.height - 1, art.mast.width, 1, Math.floor(x) - 58, top + 62 + art.mast.height, art.mast.width, 60);
        }

        if (mode === 'night') {
            ctx.fillStyle = '#d9d2ff';
            flakes.forEach(function(flake) {
                var x = flake.x - distance * flake.speed;
                ctx.fillRect(Math.floor((x % 1000 + 1000) % 1000) * width / 1000 | 0, Math.floor((flake.y + scene.clock * flake.fall) % 260) + top, 1, 1);
            });
        }

        // The compartment, whose neighbors on a wide screen are its mirror image.
        ctx.drawImage(room, left, top);
        [[left, -1], [left + room.width * 2, 1]].forEach(function(side) {
            if (side[1] < 0 ? left <= 0 : left + room.width >= width) return;
            ctx.save();
            ctx.translate(side[0], top);
            ctx.scale(-1, 1);
            ctx.drawImage(room, 0, 0);
            ctx.restore();
        });
        if (top > 0) {
            ctx.fillStyle = '#1c0b0c';
            ctx.fillRect(0, 0, width, top);
        }
    }

    // Where the river is in the valley's picture, by how far down it is.
    var RIVER = [[161, 368, 410], [164, 362, 420], [168, 348, 434], [172, 342, 446]];
    var PARAPET = 66;

    function drawValley(ctx, width, height, art, mode, scene) {
        var valley = art.valley;
        var express = art.express;
        var track = height - Math.round(Math.min(114, height * .56)); // the top of the viaduct
        var middle = Math.floor(width / 2);
        var nav = Math.round((window.innerWidth < 640 ? 92 : window.innerWidth < 1024 ? 76 : 64) / scene.pixel); // nothing's behind its text
        ctx.drawImage(art.sky, middle - 768, Math.min(0, track - 128)); // its clouds are low
        repeat(ctx, art.peaks, (width < 500 ? 575 : 460) - middle, Math.max(track - 90, nav - 32), width);

        // A few birds, now and then.
        if (mode === 'day' && !still.matches) {
            var flown = (scene.clock + 24) % 46 * 13;
            [[0, 0], [7, 3], [13, 1], [-6, 4], [19, 5]].forEach(function(bird, i) {
                var up = Math.floor(scene.clock * 5 + i * .7) % 2;
                var x = Math.floor(width * .9 - flown + bird[0]);
                var y = Math.max(nav + 2, track - 34 - Math.floor(flown / 24)) + bird[1];
                ctx.fillStyle = '#3b4560';
                ctx.fillRect(x, y, 1, 1);
                ctx.fillRect(x - 1, y - up, 1, 1);
                ctx.fillRect(x + 1, y - up, 1, 1);
            });
        }

        // Behind the parapet, and the trees on the hills at each end.
        var trip = width + express.width + 130;
        var x = Math.floor((scene.clock * 24 + express.width + width * .22) % trip) - express.width;
        ctx.drawImage(express, x, track + 4 - express.height);

        var left = middle - (width < 700 ? 420 : 404); // the church is in the middle on a phone
        repeat(ctx, valley, -left, track - PARAPET, width);

        // Light on the water.
        ctx.fillStyle = mode === 'night' ? '#ffcf8a' : '#ffffff';
        for (var start = (left % valley.width - valley.width) % valley.width; start < width; start += valley.width) {
            for (var i = 0; i < 16; i++) {
                var row = RIVER[i % RIVER.length];
                var beat = Math.floor(scene.clock * 1.3 + i * .37);
                if ((beat + i) % 3) continue;
                var place = (i * 53 + beat * 31) % (row[2] - row[1]);
                ctx.fillRect(start + row[1] + place, track - PARAPET + row[0] + i % 3, 2 + i % 2, 1);
            }
        }

        if (mode === 'night') {
            ctx.fillStyle = '#d9d2ff';
            flakes.forEach(function(flake, i) {
                if (i % 2) return;
                var x = flake.x - scene.clock * flake.speed * 6;
                ctx.fillRect(Math.floor((x % 1000 + 1000) % 1000 * width / 1000), Math.floor((flake.y + scene.clock * flake.fall * .5) % height), 1, 1);
            });
        }
    }

    makeScene(canvas, function(mode) {
        if (view === 'valley') return ['sky', 'peaks', 'valley', 'express'].map(function(name) { return name + '-' + mode; });
        return ['in-' + view].concat(['sky', 'peaks', 'hills', 'firs', 'mast'].map(function(name) { return name + '-' + mode; }));
    }, view === 'valley' ? drawValley : drawInterior);

    // Everything that moves by itself can be stopped.
    var pause = make('button', 'sleeper_pause');
    pause.type = 'button';
    pause.innerHTML = '<svg viewBox="0 0 16 16" aria-hidden="true"><path class="sleeper_pause_bars" d="M4 3h3v10H4zM9 3h3v10H9z"></path><path class="sleeper_pause_play" d="M5 2.5 13 8l-8 5.5z"></path></svg>';
    box.after(pause);
    function label() {
        pause.title = paused ? 'Start the train' : 'Pause the train';
        pause.setAttribute('aria-label', pause.title);
        pause.classList.toggle('sleeper_paused', paused);
        pause.hidden = still.matches;
    }
    pause.addEventListener('click', function() {
        paused = !paused;
        paused ? localStorage.setItem('sleeper_paused', 'on') : localStorage.removeItem('sleeper_paused');
        label();
        scenes.forEach(function(scene) { scene.start(); });
    });
    still.addEventListener('change', label);
    label();

    /*
     * The foot, where the train goes past, and then it's quiet for a while
     */

    var foot = make('div', 'sleeper_foot', document.getElementById('search_modal'));
    if (!foot.isConnected) document.body.appendChild(foot);
    foot.setAttribute('aria-hidden', 'true');
    makeScene(foot.appendChild(document.createElement('canvas')), function(mode) {
        return ['sky', 'peaks', 'hills', 'firs', 'bed', 'train'].map(function(name) { return name + '-' + mode; });
    }, function(ctx, width, height, art, mode, scene) {
        var ground = height - 20;
        ctx.drawImage(art.sky, Math.floor(width / 2) - 768, 0);
        repeat(ctx, art.peaks, 300, ground - 190, width);
        repeat(ctx, art.hills, 520, ground - 196, width);
        repeat(ctx, art.firs, 640, ground - 247, width);
        repeat(ctx, art.bed, 0, ground, width);
        ctx.fillStyle = mode === 'night' ? '#2a2450' : '#5d5650';
        ctx.fillRect(0, ground + 7, width, 2);
        ctx.fillStyle = mode === 'night' ? '#a79be0' : '#f2efe4';
        ctx.fillRect(0, ground + 7, width, 1);

        // Three cars of it, every so often. The first is a second after it's seen.
        var length = 3 * 383;
        var trip = (width + length) / 250;
        var x = Math.floor(width - (scene.clock % (trip + 26) - 1) * 250);
        if (still.matches) x = Math.floor(width * .35);
        for (var car = 0; car < 3; car++) ctx.drawImage(art.train, x + car * 383, ground + 7 - 79);
        if (x + length > 0 && x + length < width + 40) {
            ctx.fillStyle = '#ff3a1f'; // its tail lamps
            ctx.fillRect(x + length - 3, ground - 16, 2, 2);
        }
    });

    /*
     * The grand hotel, with a window for every day, and a light on in those when
     * something was published. The days' own squares are over it, clear, for what
     * they say when they're pointed at.
     */

    var hotel = document.getElementById('contribution-grid');
    if (hotel) (function() {
        var WINDOW = [11, 12];
        var SKY = 16;            // above the hotel
        var FIRST = SKY + 81 + 4; // the top of its highest windows
        var days = Array.from(hotel.querySelector('.grid').children);
        var weeks = Math.ceil(days.length / 7);
        var levels = days.map(function(day) {
            if (!day.dataset.date) return -1;
            var found = [200, 400, 500, 700].findIndex(function(n) { return day.classList.contains('bg-emerald-' + n); });
            return found + 1;
        });
        var canvas = make('canvas', 'sleeper_hotel', hotel.querySelector('.grid'));
        canvas.setAttribute('aria-hidden', 'true');
        var drifts = flakes.slice(0, 46);
        var start = 0;

        var scene = makeScene(canvas, function(mode) {
            return ['sky', 'peaks', 'hills', 'firs', 'hotel', 'hotel-windows'].map(function(name) { return name + '-' + mode; });
        }, function(ctx, width, height, art, mode, scene) {
            var left = Math.floor((width - art.hotel.width) / 2);
            ctx.drawImage(art.sky, left - 430, 0);
            repeat(ctx, art.peaks, 212 - left, -20, width); // its summit's between two domes
            repeat(ctx, art.hills, 300 - left, 30, width);
            repeat(ctx, art.firs, 90 - left, height - 268, width);
            ctx.fillStyle = mode === 'night' ? '#8f84cf' : '#efe4d2';
            ctx.fillRect(0, height - 8, width, 8);
            ctx.drawImage(art.hotel, left, SKY);
            levels.forEach(function(level, i) {
                if (level < 0) return;
                var kind = (i * 7919 + (i >> 3) * 31) % 4;
                ctx.drawImage(art['hotel-windows'], kind * WINDOW[0], level * WINDOW[1], WINDOW[0], WINDOW[1],
                    start + Math.floor(i / 7) * WINDOW[0], FIRST + i % 7 * WINDOW[1], WINDOW[0], WINDOW[1]);
            });
            if (mode === 'night') {
                ctx.fillStyle = '#e6e0ff';
                drifts.forEach(function(flake) {
                    var x = flake.x + Math.sin(scene.clock * .6 + flake.y) * 6 - scene.clock * 3;
                    ctx.fillRect(Math.floor((x % width + width) % width), Math.floor((flake.y + scene.clock * flake.fall * .7) % height), 1, 1);
                });
            }
        }, {
            size: function(box, ratio) {
                // All of it, or on a phone, as much as fits, and the rest is a swipe away.
                var pixel = box.width < 800 ? Math.round(1.34 * ratio) : Math.max(1, Math.floor(box.width * ratio / 608));
                var width = Math.max(608, Math.floor((hotel.clientWidth) * ratio / pixel));
                start = Math.floor((width - weeks * WINDOW[0]) / 2);
                var css = pixel / ratio;
                hotel.style.setProperty('--sleeper-day-width', WINDOW[0] * css + 'px');
                hotel.style.setProperty('--sleeper-day-height', WINDOW[1] * css + 'px');
                hotel.style.setProperty('--sleeper-days-left', start * css + 'px');
                hotel.style.setProperty('--sleeper-days-top', FIRST * css + 'px');
                hotel.style.setProperty('--sleeper-days-width', weeks * WINDOW[0] * css + 'px');
                hotel.style.setProperty('--sleeper-hotel-height', (SKY + 251) * css + 'px');
                return { pixel: pixel, width: width, height: SKY + 251 };
            },
        });
        hotel.scrollLeft = hotel.scrollWidth; // the end of the year is at its right
    })();

    /*
     * Charts, as mountains with the light on their left and snow on the highest
     */

    document.querySelectorAll('.viz-chart').forEach(function(chart) {
        var svg = chart.querySelector('svg');
        var values = chart.dataset.values.split(',').map(Number);
        var most = +chart.dataset.max;
        var canvas = make('canvas', 'sleeper_chart', svg);
        canvas.setAttribute('aria-hidden', 'true');

        function draw() {
            var ratio = window.devicePixelRatio || 1;
            var pixel = Math.max(1, Math.round((svg.clientWidth < 500 ? 1.5 : 2) * ratio));
            var width = canvas.width = Math.floor(svg.clientWidth * ratio / pixel);
            var height = canvas.height = Math.floor(svg.clientHeight * ratio / pixel);
            if (!width || !height) return;
            var ctx = canvas.getContext('2d');
            var image = ctx.createImageData(width, height);
            var color = rgb(getComputedStyle(chart).getPropertyValue('--viz').trim());
            var night = getMode() === 'night';
            var snow = night ? [240, 236, 255] : [255, 252, 244];
            function mix(a, b, t) { return a.map(function(v, i) { return v + (b[i] - v) * t; }); }
            var paper = night ? [6, 8, 29] : [246, 239, 224];
            var line = mix(color, night ? [255, 255, 255] : [20, 16, 34], .35);
            // From the top of a slope to the bottom, on the side that the light's on and the other.
            var rock = [0, 1].map(function(lit) {
                return [.06, .2, .36, .52, .66].map(function(t) {
                    return mix(mix(color, lit ? [255, 250, 235] : [12, 9, 34], lit ? (night ? .1 : .22) : .2), paper, t);
                });
            });
            var heights = Array.from({ length: width }, function(_, x) {
                // The highest of the days that a pixel is, so that none are lost.
                var from = x / width * (values.length - 1);
                var to = (x + 1) / width * (values.length - 1);
                var at = function(n) { var i = Math.min(Math.floor(n), values.length - 2); return values[i] + (values[i + 1] - values[i]) * (n - i); };
                var high = Math.max(at(from), at(to));
                for (var i = Math.ceil(from); i <= to; i++) high = Math.max(high, values[i]);
                return Math.round(high / most * (height - 1));
            });
            heights.forEach(function(high, x) {
                var slope = (heights[Math.min(width - 1, x + 2)] || 0) - (heights[Math.max(0, x - 2)] || 0);
                var cap = Math.max(0, high - height * .5) * .42;
                for (var depth = 0; depth <= high; depth++) {
                    var y = height - 1 - high + depth;
                    var at = (y * width + x) * 4;
                    var shade;
                    if (depth === 0) {
                        shade = cap > 1 ? snow : line;
                    } else if (depth < cap + bayer(x, y) * 5 - 2) {
                        shade = slope >= 0 ? snow : mix(snow, color, .45);
                    } else {
                        var down = y / height * 3.6 + bayer(x, y) * .9;
                        shade = rock[slope > 0 ? 1 : 0][Math.max(0, Math.min(4, Math.floor(down)))];
                    }
                    image.data.set([shade[0], shade[1], shade[2], 255], at);
                }
            });
            ctx.putImageData(image, 0, 0);
        }
        new ResizeObserver(draw).observe(svg);
        onMode(draw);
    });

    /*
     * Where a reader is
     */

    var story = document.querySelector('.article-content, .fragment_content');
    var headings = story ? Array.from(story.querySelectorAll(':is(h2, h3, h4)[id]')) : [];
    var stops = Array.from(document.querySelectorAll('.toc a[href^="#"]'));

    function here() {
        var current = null;
        headings.forEach(function(heading) { if (heading.getBoundingClientRect().top < window.innerHeight * .35) current = heading; });
        return current;
    }

    function progress() {
        var box = story.getBoundingClientRect();
        return (window.innerHeight - box.top) / box.height;
    }

    function mark() {
        var current = here();
        var passed = !!current;
        stops.forEach(function(stop) {
            var isHere = current && decodeURIComponent(stop.hash.slice(1)) === current.id;
            stop.parentElement.classList.toggle('sleeper_here', !!isHere);
            stop.parentElement.classList.toggle('sleeper_passed', passed && !isHere);
            // The list's in the page twice, for two sizes of window.
            if (isHere) passed = false;
            var next = stops[stops.indexOf(stop) + 1];
            if (next && next.closest('.toc') !== stop.closest('.toc')) passed = !!current;
        });
    }

    /*
     * A ticket, kept in this browser, which the cover shows in the woman's book
     */

    function keepTicket() {
        var kept = JSON.parse(localStorage.getItem('sleeper_ticket') || 'null');
        var path = window.location.pathname;
        var heading = here();
        if (heading && progress() < .9) {
            localStorage.setItem('sleeper_ticket', JSON.stringify({
                path: path, title: document.querySelector('.shutter_hero h1').textContent.trim(),
                hash: heading.id, heading: heading.textContent.trim(),
            }));
        } else if (kept && kept.path === path && progress() >= .9) {
            localStorage.removeItem('sleeper_ticket'); // it's been used
        }
    }

    if (story && headings.length) {
        var waiting = null;
        mark();
        window.addEventListener('scroll', function() {
            waiting = waiting || setTimeout(function() {
                waiting = null;
                if (!root.classList.contains('theme_sleeper')) return;
                mark();
                keepTicket();
            }, 120);
        }, { passive: true });
    }
})();
