@core @media @tools
Feature: Photo library tools: turn and crop, WebP copies, photos from a web address, infinite scroll

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: The owner turns a photo a quarter turn, and the turned photo is a new photo
    Given the owner uploads a 400x200 photo named "wide.jpg"
    When the owner turns the photo "wide.jpg" right
    Then the new photo is 200 by 400 pixels
    And the photo "wide.jpg" is 400 by 200 pixels

  Scenario: A crop to a square keeps the middle of the photo
    Given the owner uploads a 400x200 photo named "pano.jpg"
    When the owner crops the photo "pano.jpg" to "1:1"
    Then the new photo is 200 by 200 pixels
    And the photo "pano.jpg" is 400 by 200 pixels

  Scenario: A page shows its photo with a WebP copy first
    Given the owner uploads a 800x600 photo named "lua.jpg"
    When the owner saves the page "Photo" as "published" with the blocks:
      | type  | media  | alt | caption |
      | image | latest | Lúa |         |
    Then a visitor sees "/photo" with status 200 containing "image/webp"
    And the photo "lua.jpg" has a WebP copy

  Scenario: A photo from the local network is refused unless the owner allows it
    Given the test web server serves photos
    When the owner adds the photo at "/photo.png" from the web
    Then the library refuses the address with "media.fetch.private"

  Scenario: An address that is not http or https is refused
    When the owner adds the address "ftp://example.com/photo.png"
    Then the library refuses the address with "media.fetch.badurl"

  Scenario: The owner allows the local network, and the library adds a photo from a web address
    Given an empty data folder
    And the owner allows photos from the local network
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the test web server serves photos
    When the owner adds the photo at "/photo.png" from the web
    Then the library adds the photo
    And the photo "photo.png" is 40 by 30 pixels

  Scenario: A web address that does not hold a photo is refused
    Given an empty data folder
    And the owner allows photos from the local network
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the test web server serves photos
    When the owner adds the photo at "/text" from the web
    Then the library refuses the address with "media.fetch.notimage"

  Scenario: The library shows the next part of the photos as the owner scrolls
    Given the library holds 50 photos
    Then GET "/admin/media?fragment=1" returns 200 containing "media-card"
    And the response has header "X-Next" containing "before="
    And GET "/admin/media" returns 200 containing "data-more-end"

  Scenario: The last part of the photos has no next address
    Given the library holds 5 photos
    When GET "/admin/media?fragment=1" returns 200 containing "media-card"
    Then the response header "X-Next" is empty
