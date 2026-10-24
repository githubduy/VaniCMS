@core @media
Feature: Photo library: alt text, focal point, search, trash and bulk actions

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: The owner opens the photo library
    Then GET "/admin/media" returns 200 containing "Photo library"

  Scenario: A new photo gets its file name as a first alt text
    When I upload a 800x600 photo named "sunset-beach.jpg"
    Then GET "/admin/media" returns 200 containing "Sunset beach"
    And GET "/admin/media" returns 200 containing "sunset-beach.jpg"

  Scenario: The owner writes the alt text, and a photo without one is marked
    Given I upload a 800x600 photo named "sunset-beach.jpg"
    When the owner sets the alt text of "sunset-beach.jpg" to "Golden hour on the beach"
    Then GET "/admin/media" returns 200 containing "Golden hour on the beach"
    When the owner clears the alt text of "sunset-beach.jpg"
    Then GET "/admin/media?view=noalt" returns 200 containing "sunset-beach.jpg"
    And GET "/admin/media?view=noalt" returns 200 containing "No alt text"

  Scenario: Search finds photos by file name or alt text
    Given I upload a 800x600 photo named "sunset-beach.jpg"
    And I upload a 800x600 photo named "forest-path.jpg"
    When the owner sets the alt text of "forest-path.jpg" to "Mossy trail"
    Then GET "/admin/media?q=mossy" returns 200 containing "forest-path.jpg"
    And GET "/admin/media?q=mossy" returns 200 not containing "sunset-beach.jpg"
    And GET "/admin/media?q=sunset" returns 200 containing "sunset-beach.jpg"

  Scenario: The owner moves the focal point of a photo
    Given I upload a 800x600 photo named "sunset-beach.jpg"
    When the owner moves the focal point of "sunset-beach.jpg" to 20% 80%
    Then GET "/admin/media" returns 200 containing "object-position: 20% 80%"

  Scenario: A photo that nothing uses goes to the trash and comes back
    Given I upload a 800x600 photo named "sunset-beach.jpg"
    When the owner moves "sunset-beach.jpg" to the trash
    Then GET "/admin/media" returns 200 not containing "sunset-beach.jpg"
    And GET "/admin/media?view=trash" returns 200 containing "sunset-beach.jpg"
    When the owner restores "sunset-beach.jpg" from the trash
    Then GET "/admin/media" returns 200 containing "sunset-beach.jpg"

  Scenario: A photo used by a product stays in the library
    Given I upload a 800x600 photo named "tshirt-front.jpg"
    And I add the product "Cotton shirt" priced "250000" in category "Shirts" with option "Size" values "S, M" and the uploaded photo
    When the owner tries to move "tshirt-front.jpg" to the trash
    Then I am redirected to "/admin/media?error=inuse"
    And GET "/admin/media?error=inuse" returns 200 containing "still used by a page or product"
    And GET "/admin/media" returns 200 containing "Used in"
    And GET "/admin/media" returns 200 containing "tshirt-front.jpg"

  Scenario: Photos in the trash are deleted for good after 30 days
    Given I upload a 800x600 photo named "old-photo.jpg"
    And I upload a 800x600 photo named "recent-photo.jpg"
    And the owner moves "old-photo.jpg" to the trash
    And the owner moves "recent-photo.jpg" to the trash
    And the photo "old-photo.jpg" has been in the trash for 31 days
    When the trash is emptied
    Then the database has no photo named "old-photo.jpg"
    And the database still has the photo named "recent-photo.jpg"

  Scenario: The owner moves several photos to the trash at once
    Given I upload a 800x600 photo named "bulk-one.jpg"
    And I upload a 800x600 photo named "bulk-two.jpg"
    When the owner moves "bulk-one.jpg" and "bulk-two.jpg" to the trash at once
    Then GET "/admin/media?view=trash" returns 200 containing "bulk-one.jpg"
    And GET "/admin/media?view=trash" returns 200 containing "bulk-two.jpg"

  Scenario: The owner downloads selected photos as a zip file
    Given I upload a 800x600 photo named "zip-one.jpg"
    And I upload a 800x600 photo named "zip-two.jpg"
    When the owner downloads "zip-one.jpg" and "zip-two.jpg" as a zip
    Then the zip file has 2 photos

  Scenario: An editor can use the library, and a visitor is sent to log in
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the editor logs in with "editor@example.com" and "editor pass 42"
    Then the editor opens "/admin/media" and gets 200
    And the editor shows "Photo library"
    When a visitor opens "/admin/media"
    Then I am redirected to "/login"
